/*
 * SyncPods AAP driver: what the driver offers to SyncPods.
 *
 * Part of SyncPods, https://github.com/AristarhUcolov/SyncPods
 * License: GNU GPL v3.0 (see LICENSE in the repository root).
 *
 * internal/platform/win/aapdriver.go mirrors these values; change both.
 */
#pragma once

/*
 * Every AirPods (and Beats) device the driver serves registers this device
 * interface. {a0d34640-e062-4c8a-9290-c0a98d456e8e}
 */
DEFINE_GUID(GUID_DEVINTERFACE_SYNCPODS_AAP,
    0xa0d34640, 0xe062, 0x4c8a, 0x92, 0x90, 0xc0, 0xa9, 0x8d, 0x45, 0x6e, 0x8e);

/* Raised when the interface below changes incompatibly. */
#define SYNCPODS_AAP_VERSION 1

/*
 * Opening "<interface path>\aap" opens the AirPods control channel (L2CAP
 * PSM 0x1001) and fails when it cannot be opened. On that handle:
 *   ReadFile   returns one packet; the buffer must hold InMtu bytes,
 *   WriteFile  sends one packet of at most OutMtu bytes,
 *   CloseHandle closes the channel.
 * Reads and writes may run at the same time (open with FILE_FLAG_OVERLAPPED).
 *
 * Opening the interface path itself opens no channel: that handle only
 * answers IOCTL_SYNCPODS_AAP_GET_INFO, to find the AirPods it belongs to.
 */
#define SYNCPODS_AAP_FILE_NAME L"\\aap"

/* Output: SYNCPODS_AAP_INFO. */
#define IOCTL_SYNCPODS_AAP_GET_INFO \
    CTL_CODE(FILE_DEVICE_UNKNOWN, 0x800, METHOD_BUFFERED, FILE_ANY_ACCESS)

/* SYNCPODS_AAP_INFO.Flags */
#define SYNCPODS_AAP_FLAG_OPEN          0x1 /* the channel is open */
#define SYNCPODS_AAP_FLAG_REMOTE_CLOSED 0x2 /* the AirPods closed it */

typedef struct _SYNCPODS_AAP_INFO {
    ULONG Version;      /* SYNCPODS_AAP_VERSION */
    ULONG Flags;
    ULONGLONG Address;  /* the AirPods' Bluetooth address, 0x112233445566 for 11:22:33:44:55:66 */
    USHORT Psm;         /* 0 on a handle without a channel */
    USHORT Reserved1;
    ULONG InMtu;        /* the largest packet the AirPods may send */
    ULONG OutMtu;       /* the largest packet that can be written */
    ULONG Reserved2;
} SYNCPODS_AAP_INFO, *PSYNCPODS_AAP_INFO;
