# ReelFootprint · 观影足迹

NovaEmby 管理员插件，由 [aicf](https://github.com/484198xx) 开发。查看播放时间线、多人实时会话和观看趋势，并接入 NextEmby 查看账号流量及管理服务。

- [下载 0.2.28 安装包](https://github.com/484198xx/novaemby-reelfootprint/releases/download/reelfootprint-v0.2.28/reelfootprint-0.2.28.zip) · [查看发布说明](https://github.com/484198xx/novaemby-reelfootprint/releases/tag/reelfootprint-v0.2.28)
- [使用说明与界面截图](plugins/reelfootprint/README.md) · [0.2.28 更新记录](plugins/reelfootprint/CHANGELOG/0.2.28.md)

## 功能介绍

- **实时观看**　查看多人、多设备的播放和暂停状态，显示用户头像、海报和播放进度百分比。接入 NextEmby 后，可显示会话上报的播放城市、视频码率和实时速度。
- **播放时间线**　按用户、片名、类型、日期和播放状态查找记录，点开可查看剧集信息、退出时进度及播放详情。
- **观看趋势**　按日查看播放次数、会话时长和播放流量，点击图表可查看当天的记录。
- **账号流量**　接入 NextEmby 后，可查看每个账号近 24 小时和近 30 天的用量。单次播放流量在有可用数据时显示估算值。
- **NextEmby 管理**　在插件内查看服务器资源、活跃会话和缓存，管理账号备注、有效期及封禁状态。
- **版本提示**　打开页面时自动检查插件版本。在观影足迹或 NextEmby 管理页点击「检查更新」，可立即查询最新安装包并查看更新记录。

## 界面预览

[![观影足迹桌面概况，展示观看趋势、当前观看和近期播放](plugins/reelfootprint/screenshots/overview-desktop.png)](plugins/reelfootprint/screenshots/overview-desktop.png)

[播放时间线](plugins/reelfootprint/screenshots/timeline-desktop.png) · [每日播放流量](plugins/reelfootprint/screenshots/playback-traffic-desktop.png) · [账号流量](plugins/reelfootprint/screenshots/account-traffic-desktop.png) · [手机端概况](plugins/reelfootprint/screenshots/overview-mobile.png) · [手机端管理](plugins/reelfootprint/screenshots/nextemby-mobile.png)

截图来自本地演示环境，使用模拟账号和播放记录。

## 安装

需要已激活插件功能的 NovaEmby `0.17.7` 或更新版本，支持 Linux x86_64 和 ARM64。

- **插件商店**　添加下面的自定义仓库地址，搜索「观影足迹」。安装时确认第三方插件提示。
- **上传 ZIP**　从 Release 下载 `reelfootprint-0.2.28.zip`，在 NovaEmby 插件管理中上传安装。

```text
https://raw.githubusercontent.com/484198xx/novaemby-reelfootprint/main/index.json
```

已安装「观影档案」的用户可直接升级到「观影足迹」，保留配置和播放记录。

## 构建

需要 Go 1.24。构建使用 [NovaEmby 插件仓库模板](https://github.com/Mzxya/novaemby-plugins) 提供的 SDK 与打包工具。

```sh
go test ./plugins/reelfootprint
go run ./tools/mkrepo info -plugin plugins/reelfootprint
go run ./tools/mkrepo build -plugin plugins/reelfootprint -out dist
```

打包工具按插件 ID 生成 `viewing-journal-0.2.28.zip`，发布时改名为 `reelfootprint-0.2.28.zip`。
