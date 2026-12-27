package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mzxya/novaemby-plugins/sdk"
)

const (
	pluginReleaseAPI  = "https://api.github.com/repos/484198xx/novaemby-reelfootprint/releases/latest"
	pluginReleaseBase = "https://github.com/484198xx/novaemby-reelfootprint/releases/tag/"
	pluginReleaseTag  = "reelfootprint-v"
	pluginCheckTTL    = 30 * time.Minute
	pluginRetryTTL    = 5 * time.Minute
)

var pluginVersionPattern = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

type pluginRelease struct {
	version string
	url     string
}

type pluginReleaseChecker struct {
	mu        sync.Mutex
	checkedAt time.Time
	expiresAt time.Time
	release   pluginRelease
	checked   bool
	apiURL    string
	client    *http.Client
}

type pluginUpdateStatus struct {
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion,omitempty"`
	UpdateAvailable bool   `json:"updateAvailable"`
	ReleaseURL      string `json:"releaseURL,omitempty"`
	Checked         bool   `json:"checked"`
}

func validPluginVersion(version string) bool {
	if !pluginVersionPattern.MatchString(version) {
		return false
	}
	for _, component := range strings.Split(version, ".") {
		if _, err := strconv.ParseUint(component, 10, 64); err != nil {
			return false
		}
	}
	return true
}

func comparePluginVersions(left, right string) int {
	leftParts, rightParts := strings.Split(left, "."), strings.Split(right, ".")
	for index := range leftParts {
		leftValue, _ := strconv.ParseUint(leftParts[index], 10, 64)
		rightValue, _ := strconv.ParseUint(rightParts[index], 10, 64)
		if leftValue > rightValue {
			return 1
		}
		if leftValue < rightValue {
			return -1
		}
	}
	return 0
}

func (checker *pluginReleaseChecker) latest(ctx context.Context, refresh bool) (pluginRelease, bool) {
	if ctx == nil {
		ctx = context.Background()
	}
	started := time.Now()
	checker.mu.Lock()
	defer checker.mu.Unlock()
	// A manual check bypasses both caches, but can share a lookup that
	// completed while this request was waiting for the lock.
	if (!refresh && time.Now().Before(checker.expiresAt)) || checker.checkedAt.After(started) {
		return checker.release, checker.checked
	}
	if ctx.Err() != nil {
		return pluginRelease{}, false
	}
	release, err := fetchPluginRelease(ctx, checker.client, checker.apiURL)
	if ctx.Err() != nil {
		return pluginRelease{}, false
	}
	checker.checkedAt = time.Now()
	if err != nil {
		checker.release = pluginRelease{}
		checker.checked = false
		checker.expiresAt = checker.checkedAt.Add(pluginRetryTTL)
		return pluginRelease{}, false
	}
	checker.release = release
	checker.checked = true
	checker.expiresAt = checker.checkedAt.Add(pluginCheckTTL)
	return release, true
}

func fetchPluginRelease(ctx context.Context, client *http.Client, endpoint string) (pluginRelease, error) {
	if endpoint == "" {
		endpoint = pluginReleaseAPI
	}
	if client == nil {
		client = &http.Client{Timeout: 4 * time.Second}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return pluginRelease{}, errors.New("无法构建版本查询请求")
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "NovaEmby-ReelFootprint")
	request.Header.Set("Cache-Control", "no-cache")
	response, err := client.Do(request)
	if err != nil {
		return pluginRelease{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return pluginRelease{}, errors.New("版本查询服务暂不可用")
	}
	const maxReleaseResponse = 64 << 10
	var result struct {
		TagName    string `json:"tag_name"`
		URL        string `json:"html_url"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
		Assets     []struct {
			Name string `json:"name"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxReleaseResponse)).Decode(&result); err != nil {
		return pluginRelease{}, errors.New("版本查询响应无效")
	}
	version := strings.TrimPrefix(result.TagName, pluginReleaseTag)
	if result.Draft || result.Prerelease || version == result.TagName || !validPluginVersion(version) {
		return pluginRelease{}, errors.New("最新发布版本号格式无效")
	}
	assetName := "reelfootprint-" + version + ".zip"
	assetAvailable := false
	for _, asset := range result.Assets {
		if asset.Name == assetName {
			assetAvailable = true
			break
		}
	}
	if !assetAvailable {
		return pluginRelease{}, errors.New("最新发布没有可安装的插件包")
	}
	if result.URL != pluginReleaseBase+result.TagName {
		return pluginRelease{}, errors.New("最新发布地址无效")
	}
	return pluginRelease{version: version, url: result.URL}, nil
}

func makePluginUpdateStatus(current string, release pluginRelease, checked bool) pluginUpdateStatus {
	status := pluginUpdateStatus{CurrentVersion: current, Checked: checked}
	if !checked || !validPluginVersion(current) || !validPluginVersion(release.version) {
		return status
	}
	status.LatestVersion = release.version
	status.UpdateAvailable = comparePluginVersions(release.version, current) > 0
	if status.UpdateAvailable {
		status.ReleaseURL = release.url
	}
	return status
}

func (app *application) updateCheck(host *sdk.Host, request *sdk.Request) *sdk.Response {
	current := ""
	if host != nil {
		current = strings.TrimSpace(host.Version())
	}
	if !validPluginVersion(current) {
		return sdk.JSON(http.StatusOK, makePluginUpdateStatus(current, pluginRelease{}, false))
	}
	release, checked := app.release.latest(request.Context, request.Query.Get("refresh") == "1")
	return sdk.JSON(http.StatusOK, makePluginUpdateStatus(current, release, checked))
}
