/*
 * SyncPodsAAP.sys: opens the AirPods control channel for SyncPods.
 *
 * Part of SyncPods, https://github.com/AristarhUcolov/SyncPods
 * License: GNU GPL v3.0 (see LICENSE in the repository root).
 *
 * Windows gives user-mode programs RFCOMM and Bluetooth LE, but no L2CAP
 * channels to Bluetooth Classic devices. The AirPods control protocol (AAP:
 * noise control, conversation awareness, exact battery, renaming, ...) runs
 * on L2CAP PSM 0x1001, so this small KMDF profile driver opens that channel
 * and passes its packets to SyncPods.
 *
 * Windows creates a device node for every service a paired device lists in
 * its SDP record, AirPods' AAP service included:
 * BTHENUM\{74ec2172-0bad-4d01-8f77-997b2be0722a}. The INF installs this
 * driver on it, so there is one device per paired AirPods. Each one
 * registers GUID_DEVINTERFACE_SYNCPODS_AAP; public.h describes what a
 * handle to it does.
 *
 * Lifetime of a channel: opening "\aap" sends BRB_L2CA_OPEN_CHANNEL and
 * completes the open when the channel is up. Reads and writes are sent down
 * as BRB_L2CA_ACL_TRANSFER, each with the caller's own request, so a read
 * that waits for the AirPods never holds up a write. The channel is closed
 * in EvtFileClose, which Windows calls only after every request of the
 * handle has completed: no transfer can then still use it. The close waits
 * for the stack, so the stack never calls back about a channel whose handle
 * is gone.
 */

#include <ntddk.h>
#include <wdf.h>
#include <initguid.h>
#include <ntstrsafe.h>
#include <bthdef.h>
#include <ntintsafe.h>
#include <bthguid.h>
#include <bthioctl.h>
#include <sdpnode.h>
#include <bthddi.h>
#include <bthsdpddi.h>
#include <bthsdpdef.h>

#include "public.h"

#define AAP_PSM 0x1001

/* Packets the stack keeps for a channel while no read is waiting. */
#define INCOMING_QUEUE_DEPTH 50

typedef struct _DEVICE_CONTEXT {
    WDFIOTARGET IoTarget;
    BTH_PROFILE_DRIVER_INTERFACE Bth;
    BOOLEAN HaveBth;
    BOOLEAN HaveAddress;
    BTH_ADDR Address;
} DEVICE_CONTEXT, *PDEVICE_CONTEXT;

WDF_DECLARE_CONTEXT_TYPE_WITH_NAME(DEVICE_CONTEXT, DeviceContext)

/* One per open handle. Lock guards the three flags and the channel. */
typedef struct _FILE_CONTEXT {
    KSPIN_LOCK Lock;
    USHORT Psm;               /* 0: a handle without a channel */
    BOOLEAN HaveChannel;      /* the open succeeded: Channel must be closed */
    BOOLEAN RemoteClosed;     /* the AirPods closed the channel */
    BOOLEAN Closed;           /* the handle is gone */
    L2CAP_CHANNEL_HANDLE Channel;
    ULONG InMtu;
    ULONG OutMtu;
    WDFREQUEST CloseRequest;  /* made at open, so closing cannot run out of memory */
    struct _BRB_L2CA_CLOSE_CHANNEL CloseBrb;
} FILE_CONTEXT, *PFILE_CONTEXT;

WDF_DECLARE_CONTEXT_TYPE_WITH_NAME(FILE_CONTEXT, FileContext)

/* Every request the driver receives carries room for the BRB it becomes. */
WDF_DECLARE_CONTEXT_TYPE_WITH_NAME(BRB, RequestBrb)

DRIVER_INITIALIZE DriverEntry;
EVT_WDF_DRIVER_DEVICE_ADD EvtDeviceAdd;
EVT_WDF_OBJECT_CONTEXT_CLEANUP EvtDeviceCleanup;
EVT_WDF_DEVICE_PREPARE_HARDWARE EvtPrepareHardware;
EVT_WDF_DEVICE_FILE_CREATE EvtFileCreate;
EVT_WDF_FILE_CLOSE EvtFileClose;
EVT_WDF_IO_QUEUE_IO_READ EvtIoRead;
EVT_WDF_IO_QUEUE_IO_WRITE EvtIoWrite;
EVT_WDF_IO_QUEUE_IO_DEVICE_CONTROL EvtIoDeviceControl;
EVT_WDF_REQUEST_COMPLETION_ROUTINE OpenCompleted;
EVT_WDF_REQUEST_COMPLETION_ROUTINE TransferCompleted;

_IRQL_requires_max_(DISPATCH_LEVEL)
VOID
IndicationCallback(
    _In_ PVOID Context,
    _In_ INDICATION_CODE Indication,
    _In_ PINDICATION_PARAMETERS Parameters);

#ifdef ALLOC_PRAGMA
#pragma alloc_text(INIT, DriverEntry)
#endif

_Use_decl_annotations_
NTSTATUS
DriverEntry(PDRIVER_OBJECT DriverObject, PUNICODE_STRING RegistryPath)
{
    WDF_DRIVER_CONFIG config;

    WDF_DRIVER_CONFIG_INIT(&config, EvtDeviceAdd);
    return WdfDriverCreate(DriverObject, RegistryPath, WDF_NO_OBJECT_ATTRIBUTES,
        &config, WDF_NO_HANDLE);
}

_Use_decl_annotations_
NTSTATUS
EvtDeviceAdd(WDFDRIVER Driver, PWDFDEVICE_INIT DeviceInit)
{
    WDF_PNPPOWER_EVENT_CALLBACKS pnp;
    WDF_FILEOBJECT_CONFIG fileConfig;
    WDF_OBJECT_ATTRIBUTES attributes;
    WDF_IO_QUEUE_CONFIG queueConfig;
    WDFDEVICE device;
    PDEVICE_CONTEXT dev;
    NTSTATUS status;

    UNREFERENCED_PARAMETER(Driver);

    WDF_PNPPOWER_EVENT_CALLBACKS_INIT(&pnp);
    pnp.EvtDevicePrepareHardware = EvtPrepareHardware;
    WdfDeviceInitSetPnpPowerEventCallbacks(DeviceInit, &pnp);

    WDF_FILEOBJECT_CONFIG_INIT(&fileConfig, EvtFileCreate, EvtFileClose, WDF_NO_EVENT_CALLBACK);
    WDF_OBJECT_ATTRIBUTES_INIT_CONTEXT_TYPE(&attributes, FILE_CONTEXT);
    WdfDeviceInitSetFileObjectConfig(DeviceInit, &fileConfig, &attributes);

    WDF_OBJECT_ATTRIBUTES_INIT_CONTEXT_TYPE(&attributes, BRB);
    WdfDeviceInitSetRequestAttributes(DeviceInit, &attributes);

    WdfDeviceInitSetIoType(DeviceInit, WdfDeviceIoBuffered);
    /* The device's access rights (INF) apply to "\aap" too. */
    WdfDeviceInitSetCharacteristics(DeviceInit, FILE_DEVICE_SECURE_OPEN, TRUE);

    WDF_OBJECT_ATTRIBUTES_INIT_CONTEXT_TYPE(&attributes, DEVICE_CONTEXT);
    attributes.EvtCleanupCallback = EvtDeviceCleanup;
    status = WdfDeviceCreate(&DeviceInit, &attributes, &device);
    if (!NT_SUCCESS(status)) {
        return status;
    }

    dev = DeviceContext(device);
    dev->IoTarget = WdfDeviceGetIoTarget(device);

    status = WdfFdoQueryForInterface(device, &GUID_BTHDDI_PROFILE_DRIVER_INTERFACE,
        (PINTERFACE)&dev->Bth, (USHORT)sizeof(dev->Bth),
        BTHDDI_PROFILE_DRIVER_INTERFACE_VERSION_FOR_QI, NULL);
    if (!NT_SUCCESS(status)) {
        return status;
    }
    dev->HaveBth = TRUE;

    WDF_IO_QUEUE_CONFIG_INIT_DEFAULT_QUEUE(&queueConfig, WdfIoQueueDispatchParallel);
    queueConfig.EvtIoRead = EvtIoRead;
    queueConfig.EvtIoWrite = EvtIoWrite;
    queueConfig.EvtIoDeviceControl = EvtIoDeviceControl;
    status = WdfIoQueueCreate(device, &queueConfig, WDF_NO_OBJECT_ATTRIBUTES, WDF_NO_HANDLE);
    if (!NT_SUCCESS(status)) {
        return status;
    }

    return WdfDeviceCreateDeviceInterface(device, &GUID_DEVINTERFACE_SYNCPODS_AAP, NULL);
}

_Use_decl_annotations_
VOID
EvtDeviceCleanup(WDFOBJECT Object)
{
    PDEVICE_CONTEXT dev = DeviceContext(Object);

    if (dev->HaveBth && dev->Bth.Interface.InterfaceDereference != NULL) {
        dev->Bth.Interface.InterfaceDereference(dev->Bth.Interface.Context);
    }
    dev->HaveBth = FALSE;
}

/* The device node belongs to one paired device: ask for its address. */
_Use_decl_annotations_
NTSTATUS
EvtPrepareHardware(WDFDEVICE Device, WDFCMRESLIST ResourcesRaw, WDFCMRESLIST ResourcesTranslated)
{
    PDEVICE_CONTEXT dev = DeviceContext(Device);
    WDF_MEMORY_DESCRIPTOR output;
    BTH_DEVICE_INFO info;
    NTSTATUS status;

    UNREFERENCED_PARAMETER(ResourcesRaw);
    UNREFERENCED_PARAMETER(ResourcesTranslated);

    RtlZeroMemory(&info, sizeof(info));
    WDF_MEMORY_DESCRIPTOR_INIT_BUFFER(&output, &info, sizeof(info));
    status = WdfIoTargetSendInternalIoctlSynchronously(dev->IoTarget, NULL,
        IOCTL_INTERNAL_BTHENUM_GET_DEVINFO, NULL, &output, NULL, NULL);
    if (!NT_SUCCESS(status)) {
        return status;
    }
    dev->Address = info.address;
    dev->HaveAddress = TRUE;
    return STATUS_SUCCESS;
}

/*
 * Formats Request as IOCTL_INTERNAL_BTH_SUBMIT_BRB with Brb and sends it to
 * the Bluetooth stack. On failure the caller still owns (and completes)
 * the request.
 */
_IRQL_requires_max_(DISPATCH_LEVEL)
static NTSTATUS
SendBrb(
    _In_ WDFIOTARGET Target,
    _In_ WDFREQUEST Request,
    _In_ PBRB Brb,
    _In_ size_t Size,
    _In_ PFN_WDF_REQUEST_COMPLETION_ROUTINE Completion,
    _In_opt_ WDFCONTEXT Context)
{
    WDF_OBJECT_ATTRIBUTES attributes;
    WDFMEMORY memory;
    NTSTATUS status;

    WDF_OBJECT_ATTRIBUTES_INIT(&attributes);
    attributes.ParentObject = Request;
    status = WdfMemoryCreatePreallocated(&attributes, Brb, Size, &memory);
    if (!NT_SUCCESS(status)) {
        return status;
    }
    status = WdfIoTargetFormatRequestForInternalIoctlOthers(Target, Request,
        IOCTL_INTERNAL_BTH_SUBMIT_BRB, memory, NULL, NULL, NULL, NULL, NULL);
    if (!NT_SUCCESS(status)) {
        return status;
    }
    WdfRequestSetCompletionRoutine(Request, Completion, Context);
    if (!WdfRequestSend(Request, Target, WDF_NO_SEND_OPTIONS)) {
        return WdfRequestGetStatus(Request);
    }
    return STATUS_SUCCESS;
}

_Use_decl_annotations_
VOID
EvtFileCreate(WDFDEVICE Device, WDFREQUEST Request, WDFFILEOBJECT FileObject)
{
    PDEVICE_CONTEXT dev = DeviceContext(Device);
    PFILE_CONTEXT file = FileContext(FileObject);
    PUNICODE_STRING name = WdfFileObjectGetFileName(FileObject);
    UNICODE_STRING aapName;
    WDF_OBJECT_ATTRIBUTES attributes;
    struct _BRB_L2CA_OPEN_CHANNEL *brb;
    NTSTATUS status;

    KeInitializeSpinLock(&file->Lock);

    if (name == NULL || name->Length == 0) {
        /* A handle for IOCTL_SYNCPODS_AAP_GET_INFO only. */
        WdfRequestComplete(Request, STATUS_SUCCESS);
        return;
    }
    RtlInitUnicodeString(&aapName, SYNCPODS_AAP_FILE_NAME);
    if (!RtlEqualUnicodeString(name, &aapName, TRUE)) {
        WdfRequestComplete(Request, STATUS_OBJECT_NAME_NOT_FOUND);
        return;
    }
    if (!dev->HaveBth || !dev->HaveAddress) {
        WdfRequestComplete(Request, STATUS_DEVICE_NOT_READY);
        return;
    }

    WDF_OBJECT_ATTRIBUTES_INIT(&attributes);
    attributes.ParentObject = FileObject;
    status = WdfRequestCreate(&attributes, dev->IoTarget, &file->CloseRequest);
    if (!NT_SUCCESS(status)) {
        WdfRequestComplete(Request, status);
        return;
    }
    dev->Bth.BthInitializeBrb((PBRB)&file->CloseBrb, BRB_L2CA_CLOSE_CHANNEL);
    file->Psm = AAP_PSM;

    brb = (struct _BRB_L2CA_OPEN_CHANNEL *)RequestBrb(Request);
    dev->Bth.BthInitializeBrb((PBRB)brb, BRB_L2CA_OPEN_CHANNEL);
    brb->BtAddress = dev->Address;
    brb->Psm = file->Psm;
    brb->ChannelFlags = CF_ROLE_EITHER;
    /* Any MTU the AirPods ask for is fine; the default (672) is preferred. */
    brb->ConfigOut.Flags = CFG_MTU;
    brb->ConfigOut.Mtu.Max = 0xFFFF;
    brb->ConfigOut.Mtu.Min = L2CAP_MIN_MTU;
    brb->ConfigOut.Mtu.Preferred = L2CAP_DEFAULT_MTU;
    brb->ConfigIn.Flags = CFG_MTU;
    brb->ConfigIn.Mtu.Max = 0xFFFF;
    brb->ConfigIn.Mtu.Min = L2CAP_MIN_MTU;
    brb->ConfigIn.Mtu.Preferred = L2CAP_DEFAULT_MTU;
    brb->CallbackFlags = CALLBACK_DISCONNECT;
    brb->Callback = &IndicationCallback;
    brb->CallbackContext = FileObject;
    brb->ReferenceObject = (PVOID)WdfDeviceWdmGetDeviceObject(Device);
    brb->IncomingQueueDepth = INCOMING_QUEUE_DEPTH;

    status = SendBrb(dev->IoTarget, Request, (PBRB)brb, sizeof(*brb), OpenCompleted, FileObject);
    if (!NT_SUCCESS(status)) {
        WdfRequestComplete(Request, status);
    }
}

/* The open (create) request came back: the channel is up, or the open fails. */
_Use_decl_annotations_
VOID
OpenCompleted(WDFREQUEST Request, WDFIOTARGET Target, PWDF_REQUEST_COMPLETION_PARAMS Params, WDFCONTEXT Context)
{
    PFILE_CONTEXT file = FileContext((WDFFILEOBJECT)Context);
    struct _BRB_L2CA_OPEN_CHANNEL *brb = (struct _BRB_L2CA_OPEN_CHANNEL *)RequestBrb(Request);
    NTSTATUS status = Params->IoStatus.Status;
    KIRQL irql;

    UNREFERENCED_PARAMETER(Target);

    if (NT_SUCCESS(status)) {
        KeAcquireSpinLock(&file->Lock, &irql);
        file->Channel = brb->ChannelHandle;
        file->InMtu = brb->InResults.Params.Mtu;
        file->OutMtu = brb->OutResults.Params.Mtu;
        file->HaveChannel = TRUE;
        KeReleaseSpinLock(&file->Lock, irql);
    }
    WdfRequestComplete(Request, status);
}

/*
 * Called by the Bluetooth stack about the channel. The stack holds a
 * reference to the device object (ReferenceObject), and the channel lives no
 * longer than its handle (EvtFileClose), so the reference indications need
 * nothing from us.
 */
_Use_decl_annotations_
VOID
IndicationCallback(PVOID Context, INDICATION_CODE Indication, PINDICATION_PARAMETERS Parameters)
{
    PFILE_CONTEXT file;
    KIRQL irql;

    UNREFERENCED_PARAMETER(Parameters);

    if (Indication == IndicationRemoteDisconnect) {
        /* New reads and writes fail now; the channel is released when the handle closes. */
        file = FileContext((WDFFILEOBJECT)Context);
        KeAcquireSpinLock(&file->Lock, &irql);
        file->RemoteClosed = TRUE;
        KeReleaseSpinLock(&file->Lock, irql);
    }
}

_IRQL_requires_max_(DISPATCH_LEVEL)
static VOID
Transfer(_In_ WDFQUEUE Queue, _In_ WDFREQUEST Request, _In_ size_t Length, _In_ BOOLEAN Incoming)
{
    PDEVICE_CONTEXT dev = DeviceContext(WdfIoQueueGetDevice(Queue));
    WDFFILEOBJECT fileObject = WdfRequestGetFileObject(Request);
    PFILE_CONTEXT file;
    struct _BRB_L2CA_ACL_TRANSFER *brb;
    BOOLEAN open;
    WDFMEMORY memory;
    PVOID buffer;
    size_t size;
    KIRQL irql;
    NTSTATUS status;

    if (fileObject == NULL) {
        status = STATUS_INVALID_DEVICE_REQUEST;
        goto done;
    }
    file = FileContext(fileObject);
    if (file->Psm == 0) {
        status = STATUS_INVALID_DEVICE_REQUEST;
        goto done;
    }

    /* Channel and the MTUs never change once the open completed. */
    KeAcquireSpinLock(&file->Lock, &irql);
    open = file->HaveChannel && !file->RemoteClosed && !file->Closed;
    KeReleaseSpinLock(&file->Lock, irql);
    if (!open) {
        status = STATUS_PIPE_BROKEN;
        goto done;
    }

    /* Packets stay whole: a read must hold the largest one, a write must fit. */
    if (Length == 0 || (Incoming && Length < file->InMtu) || (!Incoming && Length > file->OutMtu)) {
        status = STATUS_INVALID_BUFFER_SIZE;
        goto done;
    }

    if (Incoming) {
        status = WdfRequestRetrieveOutputMemory(Request, &memory);
    } else {
        status = WdfRequestRetrieveInputMemory(Request, &memory);
    }
    if (!NT_SUCCESS(status)) {
        goto done;
    }
    buffer = WdfMemoryGetBuffer(memory, &size);
    if (size > MAXULONG) {
        status = STATUS_INVALID_BUFFER_SIZE;
        goto done;
    }

    brb = (struct _BRB_L2CA_ACL_TRANSFER *)RequestBrb(Request);
    dev->Bth.BthInitializeBrb((PBRB)brb, BRB_L2CA_ACL_TRANSFER);
    brb->BtAddress = dev->Address;
    brb->ChannelHandle = file->Channel;
    brb->TransferFlags = Incoming ? (ACL_TRANSFER_DIRECTION_IN | ACL_SHORT_TRANSFER_OK) : ACL_TRANSFER_DIRECTION_OUT;
    brb->BufferMDL = NULL;
    brb->Buffer = buffer;
    brb->BufferSize = (ULONG)size;

    status = SendBrb(dev->IoTarget, Request, (PBRB)brb, sizeof(*brb), TransferCompleted, NULL);
    if (NT_SUCCESS(status)) {
        return;
    }

done:
    WdfRequestComplete(Request, status);
}

_Use_decl_annotations_
VOID
EvtIoRead(WDFQUEUE Queue, WDFREQUEST Request, size_t Length)
{
    Transfer(Queue, Request, Length, TRUE);
}

_Use_decl_annotations_
VOID
EvtIoWrite(WDFQUEUE Queue, WDFREQUEST Request, size_t Length)
{
    Transfer(Queue, Request, Length, FALSE);
}

/* The stack puts the number of bytes moved into BufferSize. */
_Use_decl_annotations_
VOID
TransferCompleted(WDFREQUEST Request, WDFIOTARGET Target, PWDF_REQUEST_COMPLETION_PARAMS Params, WDFCONTEXT Context)
{
    struct _BRB_L2CA_ACL_TRANSFER *brb = (struct _BRB_L2CA_ACL_TRANSFER *)RequestBrb(Request);
    NTSTATUS status = Params->IoStatus.Status;

    UNREFERENCED_PARAMETER(Target);
    UNREFERENCED_PARAMETER(Context);

    WdfRequestCompleteWithInformation(Request, status, NT_SUCCESS(status) ? brb->BufferSize : 0);
}

_Use_decl_annotations_
VOID
EvtIoDeviceControl(WDFQUEUE Queue, WDFREQUEST Request, size_t OutputBufferLength,
    size_t InputBufferLength, ULONG IoControlCode)
{
    PDEVICE_CONTEXT dev = DeviceContext(WdfIoQueueGetDevice(Queue));
    WDFFILEOBJECT fileObject = WdfRequestGetFileObject(Request);
    PFILE_CONTEXT file;
    PSYNCPODS_AAP_INFO info;
    KIRQL irql;
    NTSTATUS status;

    UNREFERENCED_PARAMETER(OutputBufferLength);
    UNREFERENCED_PARAMETER(InputBufferLength);

    if (IoControlCode != IOCTL_SYNCPODS_AAP_GET_INFO || fileObject == NULL) {
        WdfRequestComplete(Request, STATUS_INVALID_DEVICE_REQUEST);
        return;
    }
    status = WdfRequestRetrieveOutputBuffer(Request, sizeof(*info), (PVOID *)&info, NULL);
    if (!NT_SUCCESS(status)) {
        WdfRequestComplete(Request, status);
        return;
    }

    file = FileContext(fileObject);
    RtlZeroMemory(info, sizeof(*info));
    info->Version = SYNCPODS_AAP_VERSION;
    info->Address = dev->Address;
    info->Psm = file->Psm;
    KeAcquireSpinLock(&file->Lock, &irql);
    if (file->HaveChannel && !file->Closed) {
        info->Flags = file->RemoteClosed ? SYNCPODS_AAP_FLAG_REMOTE_CLOSED : SYNCPODS_AAP_FLAG_OPEN;
        info->InMtu = file->InMtu;
        info->OutMtu = file->OutMtu;
    }
    KeReleaseSpinLock(&file->Lock, irql);
    WdfRequestCompleteWithInformation(Request, STATUS_SUCCESS, sizeof(*info));
}

/* Every request of the handle has completed: release the channel. */
_Use_decl_annotations_
VOID
EvtFileClose(WDFFILEOBJECT FileObject)
{
    PDEVICE_CONTEXT dev = DeviceContext(WdfFileObjectGetDevice(FileObject));
    PFILE_CONTEXT file = FileContext(FileObject);
    WDF_MEMORY_DESCRIPTOR brbMemory;
    BOOLEAN close;
    KIRQL irql;

    KeAcquireSpinLock(&file->Lock, &irql);
    close = file->HaveChannel && !file->Closed;
    file->Closed = TRUE;
    KeReleaseSpinLock(&file->Lock, irql);
    if (!close) {
        return;
    }

    file->CloseBrb.BtAddress = dev->Address;
    file->CloseBrb.ChannelHandle = file->Channel;
    WDF_MEMORY_DESCRIPTOR_INIT_BUFFER(&brbMemory, &file->CloseBrb, sizeof(file->CloseBrb));
    /*
     * No timeout: the stack must be done with the channel before the file
     * context goes away. It fails at once when the AirPods or the radio are
     * already gone; nothing is left to do then.
     */
    (void)WdfIoTargetSendInternalIoctlOthersSynchronously(dev->IoTarget, file->CloseRequest,
        IOCTL_INTERNAL_BTH_SUBMIT_BRB, &brbMemory, NULL, NULL, NULL, NULL);
}
