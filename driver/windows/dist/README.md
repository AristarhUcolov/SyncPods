# Driver for the SyncPods build

SyncPods for Windows carries the driver so that it can install it itself
(Settings → SyncPods driver). Before CI builds SyncPods, it puts the driver it
has just built here:

```
x64/SyncPodsAAP.inf  x64/SyncPodsAAP.sys  x64/SyncPodsAAP.cat
arm64/SyncPodsAAP.inf  arm64/SyncPodsAAP.sys  arm64/SyncPodsAAP.cat
```

For a local build with the driver, build it (see docs/DRIVER.md, "Build it
yourself") and copy `driver\windows\build\<Platform>\Release\SyncPodsAAP\*`
to `x64` (and `arm64`). Without them SyncPods builds as usual, and its driver
setup points to the driver package of the release instead.
