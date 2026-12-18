package application

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"NanoKVM-Server/proto"
	"NanoKVM-Server/utils"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

type Latest struct {
	ManifestVersion   int    `json:"manifest_version,omitempty"`
	Version           string `json:"version"`
	Name              string `json:"name"`
	Sha512            string `json:"sha512"`
	LegacySize        uint64 `json:"size"`
	SizeBytes         uint64 `json:"size_bytes,omitempty"`
	UnpackedSizeBytes uint64 `json:"unpacked_size_bytes,omitempty"`
	Url               string `json:"-"`
}

const (
	maxLatestJSONSize = 64 * 1024
)

var errNoPublishedRelease = errors.New("no release has been published yet")

var (
	latestClient       = utils.NewUpdateHTTPClient(15 * time.Second)
	packageNamePattern = regexp.MustCompile(`^nanokvm_[0-9]+\.[0-9]+\.[0-9]+\.tar\.gz$`)
	versionPattern     = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)
)

func (s *Service) GetVersion(c *gin.Context) {
	var rsp proto.Response

	// current version
	currentVersion := installedVersion()

	log.Debugf("current version: %s", currentVersion)

	// latest version
	latestVersion := ""
	latest, err := getLatest()
	if errors.Is(err, errNoPublishedRelease) {
		// Nothing has been released yet: there is nothing newer to offer.
		rsp.OkRspWithData(c, &proto.GetVersionRsp{Current: currentVersion})
		return
	}
	if err != nil {
		log.Errorf("failed to get latest version: %s", err)
		rsp.ErrRsp(c, -1, "failed to query latest version")
		return
	}
	latestVersion = latest.Version

	rsp.OkRspWithData(c, &proto.GetVersionRsp{
		Current: currentVersion,
		Latest:  latestVersion,
	})
}

// installedVersion reports the version of the application on this device.
func installedVersion() string {
	return readInstalledVersion(AppDir)
}

func readInstalledVersion(appDir string) string {
	version, err := os.ReadFile(filepath.Join(appDir, "version"))
	if err != nil {
		return "1.0.0"
	}
	return strings.ReplaceAll(string(version), "\n", "")
}

// versionCore returns the MAJOR.MINOR.PATCH numbers of a version, ignoring any
// pre-release or build suffix.
func versionCore(version string) ([3]uint64, bool) {
	var core [3]uint64
	version = strings.TrimSpace(version)
	if cut := strings.IndexAny(version, "-+"); cut >= 0 {
		version = version[:cut]
	}
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return core, false
	}
	for index, part := range parts {
		value, err := strconv.ParseUint(part, 10, 32)
		if err != nil {
			return core, false
		}
		core[index] = value
	}
	return core, true
}

// ensureNotDowngrade refuses an online update to a version older than the one
// installed. An installed version that cannot be read as MAJOR.MINOR.PATCH is
// not held against the update. Offline update is the way to go back on purpose.
func ensureNotDowngrade(installed string, offered string) error {
	installedCore, ok := versionCore(installed)
	if !ok {
		return nil
	}
	offeredCore, ok := versionCore(offered)
	if !ok {
		return errors.New("invalid latest version")
	}
	for index := range installedCore {
		if offeredCore[index] > installedCore[index] {
			return nil
		}
		if offeredCore[index] < installedCore[index] {
			return fmt.Errorf(
				"refusing to downgrade from %s to %s; use offline update to install an older version",
				strings.TrimSpace(installed), offered,
			)
		}
	}
	return nil
}

func getLatest() (*Latest, error) {
	baseURL, err := resolveUpdateBaseURL()
	if err != nil {
		return nil, err
	}

	manifestURL, err := joinUpdateURL(baseURL, "latest.json")
	if err != nil {
		return nil, err
	}
	parsedManifestURL, err := url.Parse(manifestURL)
	if err != nil {
		return nil, err
	}
	query := parsedManifestURL.Query()
	query.Set("now", fmt.Sprintf("%d", time.Now().Unix()))
	parsedManifestURL.RawQuery = query.Encode()

	request, err := utils.NewAuthenticatedRequest("GET", parsedManifestURL.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := latestClient.Do(request)
	if err != nil {
		log.Debugf("failed to request version from %s", parsedManifestURL.Redacted())
		return nil, errors.New("update server is inaccessible")
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxLatestJSONSize+1))
	if err != nil {
		log.Errorf("failed to read response: %v", err)
		return nil, err
	}

	if resp.StatusCode == http.StatusNotFound && baseURL == StableURL {
		// GitHub answers 404 for releases/latest until a release is published.
		return nil, errNoPublishedRelease
	}
	if resp.StatusCode != http.StatusOK {
		log.Errorf("server responded with status code: %d", resp.StatusCode)
		return nil, fmt.Errorf("status code %d", resp.StatusCode)
	}
	if len(body) > maxLatestJSONSize {
		return nil, fmt.Errorf("latest manifest exceeds %d bytes", maxLatestJSONSize)
	}

	var latest Latest
	if err := json.Unmarshal(body, &latest); err != nil {
		log.Errorf("failed to unmarshal response: %s", err)
		return nil, err
	}
	if err := validateLatest(&latest); err != nil {
		return nil, err
	}

	latest.Url, err = joinUpdateURL(baseURL, latest.Name)
	if err != nil {
		return nil, err
	}

	log.Debugf("get application latest version: %s", latest.Version)
	return &latest, nil
}

func joinUpdateURL(baseURL string, element string) (string, error) {
	joined, err := url.JoinPath(baseURL, element)
	if err != nil {
		return "", fmt.Errorf("join update URL: %w", err)
	}
	return joined, nil
}

func validateLatest(latest *Latest) error {
	if !versionPattern.MatchString(latest.Version) {
		return errors.New("invalid latest version")
	}
	if !packageNamePattern.MatchString(latest.Name) {
		return errors.New("invalid update package name")
	}
	digest, err := base64.StdEncoding.DecodeString(latest.Sha512)
	if err != nil || len(digest) != 64 {
		return errors.New("invalid update package sha512")
	}
	if latest.LegacySize == 0 {
		return errors.New("invalid update package size")
	}
	switch latest.ManifestVersion {
	case 0, 1:
		return nil
	case 2:
		if latest.SizeBytes == 0 || latest.SizeBytes > maxPackageSize {
			return errors.New("invalid update package size_bytes")
		}
		if latest.UnpackedSizeBytes == 0 || latest.UnpackedSizeBytes > maxExpandedSize {
			return errors.New("invalid update package unpacked_size_bytes")
		}
		return nil
	default:
		return errors.New("unsupported update manifest version")
	}
}

func preflightManifestSpace(path string, latest *Latest) error {
	if latest.ManifestVersion != 2 {
		return nil
	}
	return ensureFreeSpace(path, latest.SizeBytes)
}

func validateDownloadedSize(latest *Latest, written uint64) error {
	if written > maxPackageSize {
		return fmt.Errorf("update package exceeds %d bytes", maxPackageSize)
	}
	if latest.ManifestVersion == 2 && written != latest.SizeBytes {
		return fmt.Errorf("update package size mismatch: expected %d bytes, got %d", latest.SizeBytes, written)
	}
	return nil
}

func validateExpandedSize(latest *Latest, expanded uint64) error {
	if latest.ManifestVersion == 2 && expanded != latest.UnpackedSizeBytes {
		return fmt.Errorf("update package expanded size mismatch: expected %d bytes, got %d", latest.UnpackedSizeBytes, expanded)
	}
	return nil
}
