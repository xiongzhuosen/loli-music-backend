# music-backend

把 [music-lib](https://github.com/guohuiyuan/music-lib) 的音源能力包装成一套 JSON HTTP 接口。

## 构建

```bash
go build -o music-backend .
```

需要 Go 1.25 或更高版本。

## 运行

```bash
MUSIC_BACKEND_ADDR=127.0.0.1:18090 ./music-backend
```

| 环境变量 | 说明 | 默认值 |
| --- | --- | --- |
| `MUSIC_BACKEND_ADDR` | 监听地址 | `127.0.0.1:18090` |
| `MUSIC_BACKEND_SOURCES` | 启用的音源，逗号分隔 | 全部启用 |

## 接口

`GET /health` 返回版本与音源列表，`GET /api/sources` 返回各音源的能力矩阵。其余接口见 `main.go` 中的路由注册。

## 许可

GNU Affero General Public License v3.0，全文见 [LICENSE](LICENSE)；附加条款（对应源码地址、商业许可、署名要求）见 [NOTICE](NOTICE)。

AGPL-3.0 允许商业使用，也可以收费，前提是遵守它的条款：分发本程序或其衍生作品时，整体须以 AGPL-3.0 授权并向接收者提供完整源码；将其作为网络服务向他人提供时，须向这些使用者提供完整源码。若无法接受（例如需要闭源分发或闭源运营），须另行取得著作权人的书面许可。

本程序的对应源码即本仓库。依 AGPL-3.0 第 7(b)、7(c) 条，再分发或以其提供网络服务时，须在显著位置保留本项目名称、作者署名与仓库地址，不得虚假陈述来源。

## 第三方

依赖 [github.com/guohuiyuan/music-lib](https://github.com/guohuiyuan/music-lib)，以 AGPL-3.0 授权，著作权人为其作者。本仓库不包含该库的源码，仅通过 Go 模块引用。
