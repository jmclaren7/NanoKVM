package application

const (
	// StableURL is where this fork publishes its update packages: the assets
	// of the GitHub Release marked "latest". The release workflow attaches
	// latest.json and nanokvm_<version>.tar.gz to every release.
	StableURL = "https://github.com/jmclaren7/NanoKVM/releases/latest/download"

	// legacyUpstreamURL is the upstream vendor's update server. It is kept only
	// to recognise it in a stored configuration; nothing is fetched from it.
	legacyUpstreamURL = "https://cdn.sipeed.com/nanokvm"

	AppDir    = "/kvmapp"
	BackupDir = "/root/old"
	CacheDir  = "/root/.kvmcache"

	updateWorkspacePrefix = "nanokvm-update-"
	cacheDirMode          = 0o700
	maxPackageSize        = uint64(1 << 30)
	maxExpandedSize       = uint64(2 << 30)
	maxArchiveEntries     = 100_000
	minFreeReserve        = uint64(128 << 20)
	freeReservePercent    = uint64(5)
)

type Service struct{}

func NewService() *Service {
	return &Service{}
}
