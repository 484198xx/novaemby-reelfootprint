# ReelFootprint · 观影足迹

NovaEmby 管理员插件，由 [aicf](https://github.com/484198xx) 开发。查看播放时间线、多人实时会话和观看趋势，并接入 NextEmby 查看账号流量及管理服务。

- [下载 0.2.22 安装包](https://github.com/484198xx/novaemby-reelfootprint/releases/tag/viewing-journal-v0.2.22)
- [使用说明与界面截图](plugins/viewing-journal/README.md) · [0.2.22 更新记录](plugins/viewing-journal/CHANGELOG/0.2.22.md)

## 安装

需要已激活插件功能的 NovaEmby `0.17.7` 或更新版本，支持 Linux x86_64 和 ARM64。

- **插件商店**　添加下面的自定义仓库地址，搜索「观影档案」。安装时确认第三方插件提示。
- **上传 ZIP**　从 Release 下载 `viewing-journal-0.2.22.zip`，在 NovaEmby 插件管理中上传安装。

```text
https://raw.githubusercontent.com/484198xx/novaemby-reelfootprint/main/index.json
```

## 构建

需要 Go 1.24。构建使用 [NovaEmby 插件仓库模板](https://github.com/Mzxya/novaemby-plugins) 提供的 SDK 与打包工具。

```sh
go test ./plugins/viewing-journal
go run ./tools/mkrepo check -plugin plugins/viewing-journal
go run ./tools/mkrepo build -plugin plugins/viewing-journal -out dist
```
