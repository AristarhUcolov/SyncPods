// Honest feature matrix: what SyncPods can do on each platform.
//   yes     – implemented by SyncPods
//   exp     – implemented, experimental (or needs root on Android)
//   driver  – Windows: works with the SyncPods driver (test mode for now)
//   native  – works out of the box through standard Bluetooth / the OS
//   planned – on the roadmap
//   no      – impossible outside Apple's ecosystem (needs iCloud, Siri, Find My, ...)
//   na      – derived: "no" on this system although another system has it
// Names: i18n "f.<id>", notes: "f.<id>.n", groups: "fg.<group>".

export const GROUPS = ['connect', 'battery', 'custom', 'media', 'noise', 'spatial', 'siri', 'calls', 'find', 'ecosystem', 'access', 'health', 'maint', 'usage'];

// [id, group, windows, linux, android]
const RAW = [
  ['autoConnect', 'connect', 'native', 'native', 'native'],
  ['popup', 'connect', 'yes', 'yes', 'yes'],
  ['appleAccount', 'connect', 'no', 'no', 'no'],
  ['icloud', 'connect', 'no', 'no', 'no'],
  ['autoSwitch', 'connect', 'no', 'no', 'no'],
  ['manualSwitch', 'connect', 'native', 'yes', 'native'],
  ['connectSettings', 'connect', 'native', 'yes', 'native'],

  ['battEach', 'battery', 'yes', 'yes', 'yes'],
  ['battCase', 'battery', 'yes', 'yes', 'yes'],
  ['battLow', 'battery', 'yes', 'yes', 'yes'],
  ['battExact', 'battery', 'exp', 'yes', 'exp'],
  ['battOptimized', 'battery', 'driver', 'exp', 'exp'],
  ['battWidget', 'battery', 'yes', 'yes', 'yes'],
  ['battHistory', 'battery', 'yes', 'yes', 'yes'],

  ['rename', 'custom', 'no', 'yes', 'exp'],
  ['pressHold', 'custom', 'native', 'native', 'native'],
  ['modeCycle', 'custom', 'driver', 'yes', 'exp'],
  ['pressSpeed', 'custom', 'driver', 'exp', 'exp'],
  ['volSwipe', 'custom', 'driver', 'exp', 'exp'],
  ['earDetToggle', 'custom', 'driver', 'exp', 'exp'],
  ['caseSounds', 'custom', 'driver', 'exp', 'exp'],
  ['toneVolume', 'custom', 'driver', 'exp', 'exp'],

  ['mediaControls', 'media', 'native', 'native', 'native'],
  ['volume', 'media', 'native', 'native', 'native'],
  ['earDetection', 'media', 'yes', 'yes', 'yes'],
  ['autoPause', 'media', 'yes', 'yes', 'yes'],
  ['autoResume', 'media', 'yes', 'yes', 'yes'],
  ['oneBud', 'media', 'native', 'native', 'native'],
  ['appleMusic', 'media', 'native', 'native', 'native'],
  ['customEq', 'media', 'driver', 'exp', 'exp'],
  ['sleepDetect', 'media', 'driver', 'exp', 'exp'],

  ['anc', 'noise', 'driver', 'yes', 'exp'],
  ['transparency', 'noise', 'driver', 'yes', 'exp'],
  ['adaptive', 'noise', 'driver', 'yes', 'exp'],
  ['noiseQuick', 'noise', 'driver', 'yes', 'exp'],
  ['ca', 'noise', 'driver', 'yes', 'exp'],
  ['oneBudAnc', 'noise', 'driver', 'yes', 'exp'],
  ['pv', 'noise', 'driver', 'yes', 'exp'],
  ['lsr', 'noise', 'native', 'native', 'native'],
  ['hearingTest', 'noise', 'no', 'no', 'no'],
  ['hearingAid', 'noise', 'no', 'exp', 'no'],
  ['liveListen', 'noise', 'exp', 'exp', 'exp'],
  ['convBoost', 'noise', 'no', 'exp', 'no'],
  ['transpCustom', 'noise', 'no', 'exp', 'no'],

  ['spatial', 'spatial', 'no', 'no', 'no'],
  ['spatialPersonal', 'spatial', 'no', 'no', 'no'],
  ['headTracking', 'spatial', 'driver', 'exp', 'exp'],
  ['atmos', 'spatial', 'native', 'native', 'native'],
  ['adaptiveEq', 'spatial', 'native', 'native', 'native'],

  ['siri', 'siri', 'no', 'no', 'no'],
  ['assistant', 'siri', 'native', 'native', 'native'],
  ['announceCalls', 'siri', 'no', 'no', 'exp'],
  ['announceNotif', 'siri', 'no', 'exp', 'exp'],

  ['callsAnswer', 'calls', 'native', 'native', 'native'],
  ['callPress', 'calls', 'driver', 'exp', 'exp'],
  ['mic', 'calls', 'native', 'native', 'native'],
  ['micSide', 'calls', 'driver', 'exp', 'exp'],
  ['callNoise', 'calls', 'native', 'native', 'native'],
  ['voiceIsolation', 'calls', 'no', 'no', 'no'],
  ['facetime', 'calls', 'no', 'no', 'no'],
  ['headGestures', 'calls', 'no', 'no', 'exp'],
  ['translate', 'calls', 'no', 'no', 'no'],

  ['findMy', 'find', 'no', 'no', 'no'],
  ['precision', 'find', 'no', 'no', 'no'],
  ['leftBehind', 'find', 'no', 'no', 'no'],
  ['lastSeen', 'find', 'yes', 'yes', 'yes'],

  ['shareAudio', 'ecosystem', 'no', 'exp', 'no'],
  ['appleDevices', 'ecosystem', 'no', 'no', 'no'],
  ['iphoneSettings', 'ecosystem', 'yes', 'yes', 'yes'],

  ['balance', 'access', 'yes', 'yes', 'native'],
  ['mono', 'access', 'native', 'native', 'native'],
  ['bgSounds', 'access', 'yes', 'yes', 'yes'],
  ['accessAudio', 'access', 'no', 'no', 'no'],

  ['health', 'health', 'no', 'no', 'no'],

  ['fwVersion', 'maint', 'driver', 'yes', 'exp'],
  ['fwUpdate', 'maint', 'no', 'no', 'no'],
  ['reset', 'maint', 'yes', 'yes', 'yes'],
  ['reconnect', 'maint', 'native', 'yes', 'native'],

  ['headset', 'usage', 'native', 'native', 'native'],
  ['entertainment', 'usage', 'native', 'native', 'native'],
  ['videoCalls', 'usage', 'native', 'native', 'native'],
  ['thirdParty', 'usage', 'native', 'native', 'native'],
];

const PLATFORMS = ['windows', 'linux', 'android'];

export const FEATURES = RAW.map(([id, group, windows, linux, android]) => {
  const f = { id, group, windows, linux, android };
  // "Apple only" is reserved for what no other system can do.
  const elsewhere = PLATFORMS.some((p) => f[p] !== 'no');
  for (const p of PLATFORMS) if (f[p] === 'no' && elsewhere) f[p] = 'na';
  return f;
});

export const STATUSES = ['yes', 'exp', 'driver', 'native', 'planned', 'na', 'no'];
