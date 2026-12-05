# ReelFootprint · 观影足迹

NovaEmby 管理员插件，由 [aicf](https://github.com/484198xx) 开发。查看播放时间线、多人实时会话和观看趋势，并接入 NextEmby 查看账号流量及管理服务。

- [下载 0.2.23 安装包](https://github.com/484198xx/novaemby-reelfootprint/releases/tag/reelfootprint-v0.2.23)
- [使用说明与界面截图](plugins/reelfootprint/README.md) · [0.2.23 更新记录](plugins/reelfootprint/CHANGELOG/0.2.23.md)

## 安装

需要已激活插件功能的 NovaEmby `0.17.7` 或更新版本，支持 Linux x86_64 和 ARM64。

- **插件商店**　添加下面的自定义仓库地址，搜索「观影足迹」。安装时确认第三方插件提示。
- **上传 ZIP**　从 Release 下载 `reelfootprint-0.2.23.zip`，在 NovaEmby 插件管理中上传安装。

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

打包工具按插件 ID 生成 `viewing-journal-0.2.23.zip`，发布时改名为 `reelfootprint-0.2.23.zip`。
