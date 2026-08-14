# 关于
天翼云盘 CLI 客户端（修复版）— 基于 PC-mode 登录体系，支持个人云/家庭云操作、token 缓存自动续期、HTTP 协议级测试守护。

基于 GO 语言实现。仿 Linux shell 文件处理命令的天翼云盘命令行客户端。

**本仓库为修复版（cloudpan189-go-revive），解决了天翼云盘API变更导致的登录失败问题，并全面重构了 PC 模式登录与操作体系。**

## 修复与改进说明

### 原版问题
原版 `cloudpan189-go` 因天翼云盘登录API格式变更，正则表达式无法匹配新页面，导致登录时出现 `panic: runtime error: index out of range` 错误。旧 web 登录路径（`COOKIE_LOGIN_USER` cookie）已死，走 web 协议的 `login`/`logout`/`who`/`family`/`su` 等命令全部失效。

### 本仓库修复与改进
1. **修复 `AppLogin` 正则表达式**，适配新登录页面格式，添加安全检查防止崩溃
2. **支持 AppToken 模式**（SessionKey/SessionSecret），绕过 SessionKey IP 绑定限制
3. **新增 PC 模式登录体系**：`pc-login`（别名 `login`）作为唯一登录入口，基于 `cloudpan.AppLogin` + token 缓存
4. **PC token 缓存机制**：登录后 token 自动缓存到 `~/.cloud189/pc_token_cache.json`，支持过期自动续期
5. **Stale session 检测与 fallback**：`GetActiveUser`/`GetActivePanClient` 检测 session 过期后自动走 PC cache fallback，避免 nil crash
6. **BUG 修复**（5 个来自 NAS 真实测试 + 系统性同类模式清除）：
   - BUG-2: `AppCreateBatchTask` 硬编码 FamilySessionKey → 新增 `batchTaskSessionKeys(familyId)` helper 按 familyId 区分
   - BUG-3: `SharePrivate` 空列表 panic → API 库层 `cloudpan189-api` 统一空列表保护，command 层 `RunShareList` 安全 range（无 `ShareLinkList[0]` 索引）
   - BUG-1: quota 显示"登录超时" → 捕获 `ApiCodeTokenExpiredCode`，输出 PC-mode 友好提示
   - BUG-4: pipe 输入 crash → `Pause()`/`Resume()` nil 保护
   - BUG-5: nil pointer 风险 → `getBatchTaskInfoList` nil guard
   - **系统性清除**：upload.go / backup.go / import_file.go / upload_task_unit.go / cp_mv.go 五文件统一替换为 `AppCreateBatchTask`
   - `AppCreateBatchTask` 扩展支持 COPY/MOVE 类型
7. **测试体系重建**：
   - HTTP 协议级测试（7 个 httptest server 用例，验证请求 header/body）
   - 单元测试（9 个，batch_task_session_keys + app_batch_task + share）
   - 调用契约测试（4 个，rm/cp/mv/upload_task_unit/backup/import_file 的调用契约）
   - E2E 测试骨架（4 个 skip-if-no-creds，NAS 上可跑）
   - stale session fallback 测试、pc-login display 测试、upload XML error handling 测试
8. **旧登录命令彻底移除**：`login`/`logout`/`loglist`/`who`/`family`/`su` 已移除（功能由 `pc-login` + PC 命令取代）

## PC 模式登录与操作体系

### 登录：`pc-login`（别名 `login`）

`pc-login` 是唯一登录入口（旧 web 登录命令已彻底移除）。登录成功后 token 自动缓存到 `~/.cloud189/pc_token_cache.json`，后续所有 PC 命令优先读缓存，token 过期前自动续期。`GetActiveUser`/`GetActivePanClient` 内置 stale session 检测，缓存失效时自动重新登录，不会 nil crash。

```shell
# 方式一：命令行传密码
cloudpan189-go pc-login -u=138xxxxxx12 -p=your_password

# 方式二：密码文件
cloudpan189-go pc-login -u=138xxxxxx12 --password-file=/path/to/pass

# 方式三：环境变量（推荐，不暴露密码在进程参数中）
export CLOUD189_USERNAME=138xxxxxx12
export CLOUD189_PASSWORD=your_password
cloudpan189-go pc-login

# 前向兼容：login 是 pc-login 的别名，以下等价
cloudpan189-go login -u=138xxxxxx12 -p=your_password
```

凭证优先级：`--password` > `CLOUD189_PASSWORD` > `--password-file`（取第一行）

登录成功后输出账号名和 token 缓存路径。使用 `--info` 查看缓存状态（含过期倒计时），`--clear` 清除指定账号的缓存。

**注意**：`quota` 命令在 PC 模式下会显示"PC-mode 不支持 quota 查询（需要 Web cookie），请使用 Web 端登录查看配额"——这是预期行为（GetUserInfo 需要 SSO cookie，PC session 没有）。

### PC 命令列表

| 命令 | 用法 | 行为 |
|---|---|---|
| `pc-login` / `login` | `-u <user> -p <pass>` 或 `--password-file` | AppLogin + token 缓存，过期自动续期 |
| `pc-ls <path>` | `/` 列根，`/<sub>` 列子 | 临时登录，TSV 格式输出 |
| `pc-mv <src> <dest> --yes` | 移动文件/文件夹 | 移后 `listFiles(dest)` 双重断言 + 失败回滚 |
| `pc-rm <file_id> --yes` | 删除 | 删后 `listFiles(parent)` 断言 + 警告"不可逆"（删除后文件进回收站 24h） |
| `pc-mkdir <parent> <name>` | 创建子目录 | 仅 E2E 用 |

**不写 `~/.cloud189/`**（pc-ls/pc-mv/pc-rm/pc-mkdir 每次临时登录）；**写 `~/.cloud189/`**（pc-login 持久化 token 缓存）。

**交互式 CLI 下的 PC 命令**：进入交互模式后，所有 PC 命令（pc-ls/pc-mv/pc-rm 等）会先读 `pc_token_cache.json`，命中有效缓存则直接使用，无需每次重新登录。

# 特色
1. 多平台支持, 支持 Windows, macOS, linux, android, iOS等
2. 天翼云盘多用户支持
3. 支持个人云，家庭云无缝切换
4. 支持导入/导出功能，快速备份（导出）和恢复（导入）网盘文件。利用该功能可以进行跨网盘迁移文件
5. [下载](docs/manual.md#下载文件目录)网盘内文件, 支持多个文件或目录下载, 支持断点续传和单文件并行下载
6. [上传](docs/manual.md#上传文件目录)本地文件, 支持多个文件或目录上传

# 目录
- [关于](#关于)
- [特色](#特色)
- [如何安装](#如何安装)
  - [Go 语言安装（国内网络环境）](#go-语言安装国内网络环境)
  - [Go 依赖包下载（解决网络问题）](#go-依赖包下载解决网络问题)
  - [从源码编译](#从源码编译推荐)
  - [直接下载安装](#直接下载安装)
  - [apt安装](#apt安装)
  - [yum安装](#yum安装)
  - [brew安装](#brew安装)
  - [winget安装](#winget安装)
- [如何使用](#如何使用)
  - [基本使用](#基本使用)
    - [修改配置目录](#修改配置目录)
    - [启动程序](#启动程序)
    - [查看帮助](#查看帮助)
    - [登录](#登录)
    - [查看文件列表](#查看文件列表)
    - [下载文件](#下载文件)
    - [上传文件](#上传文件)
    - [创建分享链接](#创建分享链接)
    - [签到](#签到)
  - [更多命令](#更多命令)
- [常见问题](#常见问题)
  * [1. 如何开启Debug调试日志](#1-如何开启Debug调试日志)
  * [2. 网络问题解决方案](#2-网络问题解决方案)
- [交流反馈](#交流反馈)
- [鸣谢](#鸣谢)

# 如何安装

## 从源码编译（推荐）

本修复版建议从源码编译，以确保使用最新的API适配代码。

### 环境要求
- Go 1.22+ （推荐 1.22.0 或更高版本）
- Git

### Go 语言安装（国内网络环境）

由于 Go 官方下载地址 `go.dev` 在国内访问不稳定，建议使用以下方式安装：

#### Windows 安装 Go

**方法一：使用 winget（推荐）**
```powershell
winget install GoLang.Go
```
安装完成后重启终端，验证安装：
```powershell
go version
```

**方法二：使用国内镜像下载 MSI 安装包**
```powershell
# 从中科大镜像下载 Go 1.22.0
curl -L -o go1.22.0.windows-amd64.msi https://mirrors.ustc.edu.cn/golang/go1.22.0.windows-amd64.msi

# 安装
msiexec /i go1.22.0.windows-amd64.msi /quiet /norestart

# 验证（需要重启终端或刷新环境变量）
$env:Path = [System.Environment]::GetEnvironmentVariable("Path","Machine") + ";" + [System.Environment]::GetEnvironmentVariable("Path","User")
go version
```

其他国内镜像：
- 中科大镜像：https://mirrors.ustc.edu.cn/golang/
- 南京大学镜像：https://mirrors.nju.edu.cn/golang/

#### Linux 安装 Go

```bash
# 从中科大镜像下载
wget https://mirrors.ustc.edu.cn/golang/go1.22.0.linux-amd64.tar.gz

# 解压到 /usr/local
sudo tar -C /usr/local -xzf go1.22.0.linux-amd64.tar.gz

# 配置环境变量
echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.bashrc
source ~/.bashrc

# 验证
go version
```

#### macOS 安装 Go

```bash
# 使用 Homebrew
brew install go

# 或从中科大镜像下载
curl -L -o go1.22.0.darwin-amd64.tar.gz https://mirrors.ustc.edu.cn/golang/go1.22.0.darwin-amd64.tar.gz
sudo tar -C /usr/local -xzf go1.22.0.darwin-amd64.tar.gz
```

### Go 依赖包下载（解决网络问题）

Go 编译时需要下载依赖包，默认使用 `proxy.golang.org`，在国内经常连接超时。请配置国内镜像：

#### 临时设置（单次编译使用）

**Windows PowerShell:**
```powershell
$env:GOPROXY="https://goproxy.cn,direct"
go build -o cloudpan189-go.exe
```

**Linux/macOS:**
```bash
export GOPROXY="https://goproxy.cn,direct"
go build -o cloudpan189-go
```

#### 永久设置（推荐）

**Windows PowerShell:**
```powershell
# 设置用户环境变量
[System.Environment]::SetEnvironmentVariable("GOPROXY", "https://goproxy.cn,direct", "User")

# 或使用 go env 命令
go env -w GOPROXY="https://goproxy.cn,direct"
```

**Linux/macOS:**
```bash
# 写入 shell 配置文件
echo 'export GOPROXY="https://goproxy.cn,direct"' >> ~/.bashrc
source ~/.bashrc

# 或使用 go env 命令
go env -w GOPROXY="https://goproxy.cn,direct"
```

#### 可用的国内 Go 代理镜像

| 镜像地址 | 提供方 | 状态 |
|---------|--------|------|
| https://goproxy.cn | 七牛云 | 推荐，稳定 |
| https://goproxy.io | 社区 | 稳定 |
| https://mirrors.aliyun.com/goproxy/ | 阿里云 | 企业级 |
| https://mirrors.huaweicloud.com/goproxy/ | 华为云 | 企业级 |

**推荐配置：**
```bash
# 多镜像备份，提高稳定性
GOPROXY="https://goproxy.cn,https://goproxy.io,direct"
```

#### 网络问题排查

如果编译时出现以下错误：
```
dial tcp 142.251.34.209:443: connectex: Connection timed out
```

说明正在访问 `proxy.golang.org`（官方代理），请确认 GOPROXY 已正确设置：
```bash
# 检查当前代理设置
go env GOPROXY

# 应显示为国内镜像，而非默认的 https://proxy.golang.org
```

### Windows 编译步骤

```powershell
# 1. 克隆仓库
git clone https://gitcode.com/nawenyu139/cloudpan189-go-revive.git
cd cloudpan189-go-revive

# 2. 配置Go环境（可选，避免污染全局）
$env:GOPATH="D:\Project\eCloudGo\gopath"
$env:GOCACHE="D:\Project\eCloudGo\gocache"
$env:GOPROXY="https://goproxy.cn,direct"

# 3. 编译
go build -o cloudpan189-go.exe

# 4. 测试
.\cloudpan189-go.exe -h
```

### Linux/macOS 编译步骤

```bash
# 1. 克隆仓库
git clone https://gitcode.com/nawenyu139/cloudpan189-go-revive.git
cd cloudpan189-go-revive

# 2. 配置Go环境（可选）
export GOPROXY="https://goproxy.cn,direct"

# 3. 编译
go build -o cloudpan189-go

# 4. 测试
./cloudpan189-go -h
```

### 编译说明
- 编译产物为单个可执行文件，无需额外依赖
- `gopath/` 和 `gocache/` 目录已自动排除，不会提交到仓库
- 如遇到网络问题，请使用国内镜像：`GOPROXY=https://goproxy.cn,direct`

## 直接下载安装

> ⚠️ **重要**：以下链接指向原版 `tickstep/cloudpan189-go` 的发布包，**不含本修复版的 PC-mode 登录与 BUG 修复**。原版编译产物登录会因 API 变更触发 `panic: runtime error: index out of range`。**推荐从源码编译**（见上方"从源码编译"章节）。保留此段仅供架构标签参考。

可以直接在原版仓库 [发布页](https://github.com/tickstep/cloudpan189-go/releases) 下载安装包，解压后使用。

要特别注意安装包的标签，不同的标签对应不同架构的系统，相关版本文件的标签说明如下：
1. arm / armv5 / armv7 : 适用32位ARM系统
2. arm64 : 适用64位ARM系统
3. 386 / x86 : 适用32系统，包括Intel和AMD的CPU系统
4. amd64 / x64 : 适用64位系统，包括Intel和AMD的CPU系统
5. mips : 适用MIPS指令集的CPU，例如国产龙芯CPU
6. macOS amd64适用Intel CPU的机器，macOS arm64目前主要是适用苹果M1芯片的机器
7. iOS arm64适用iPhone手机，并且必须是越狱的手机才能正常运行

参考例子：
```shell
wget https://github.com/tickstep/cloudpan189-go/releases/download/v0.1.3/cloudpan189-go-v0.1.3-linux-amd64.zip
unzip cloudpan189-go-v0.1.3-linux-amd64.zip
cd cloudpan189-go-v0.1.3-linux-amd64
./cloudpan189-go
```

## apt安装
适用于apt包管理器的系统，例如Ubuntu，国产deepin深度操作系统等。目前只支持amd64和arm64架构的机器。
```shell
sudo curl -fsSL http://file.tickstep.com/apt/pgp | gpg --dearmor | sudo tee /etc/apt/trusted.gpg.d/tickstep-packages-archive-keyring.gpg > /dev/null && echo "deb [signed-by=/etc/apt/trusted.gpg.d/tickstep-packages-archive-keyring.gpg arch=amd64,arm64] http://file.tickstep.com/apt cloudpan189-go main" | sudo tee /etc/apt/sources.list.d/tickstep-cloudpan189-go.list > /dev/null && sudo apt-get update && sudo apt-get install -y cloudpan189-go
 
```

## yum安装
适用于yum包管理器的系统，例如CentOS、RockyLinux等。目前只支持amd64和arm64架构的机器。
```shell
sudo curl -fsSL http://file.tickstep.com/rpm/cloudpan189-go/cloudpan189-go.repo | sudo tee /etc/yum.repos.d/tickstep-cloudpan189-go.repo > /dev/null && sudo yum install cloudpan189-go -y
 
```

## brew安装
适用于brew包管理器的系统，主要是苹果macOS系统。目前只支持amd64和arm64架构(Apple Silicon)的机器。
```shell
brew install cloudpan189-go
    
```
由于brew默认安装在系统目录下面，这样配置文件也默认存放在系统目录里了，建议设置系统变量进行配置文件的单独存储，例如
```shell
export CLOUD189_CONFIG_DIR=/Users/tickstep/Applications/cloud189/config
```

## winget安装
适用于Windows系统的winget包管理器。目前只支持x86和x64架构的机器。

更新源（可选）
```powershell
winget source update
 
```
安装
```powershell
winget install tickstep.cloudpan189-go --silent
 
```

# 如何使用
完整和详细的命令说明请查看手册：[命令手册](docs/manual.md)

1. Windows
   程序应在 命令提示符 (Command Prompt) 或 PowerShell 中运行.   
   也可直接双击程序运行, 具体使用方法请参见 [命令列表及说明](docs/manual.md#命令列表及说明)

2. Linux / macOS
   程序应在 终端 (Terminal) 运行.   
   具体使用方法请参见 [命令列表及说明](docs/manual.md#命令列表及说明)

如果程序运行时输出乱码, 请检查下终端的编码方式是否为 `UTF-8`.

如果没有带任何参数运行程序, 程序将会进入仿Linux shell系统用户界面的CLI交互模式, 可直接运行相关命令.   
在交互模式下, 光标所在行的前缀应为 `cloudpan189-go >`, 如果登录了帐号则格式为 `cloudpan189-go:<工作目录> <用户昵称>$ `

程序内置了相关命令的使用说明，你可以通过运行`命令 -h`的方式获取命令的使用说明，例如：`upload -h`获取上传命令的使用说明。

## 基本使用
本程序支持天翼云盘大多数命令操作，这里只介绍基本的使用，更多更详细的命令请查看手册：[命令手册](docs/manual.md)。

### 修改配置目录
你可以指定程序配置文件的存储路径，如果没有指定，程序会使用默认的目录。   
方法为设置环境变量`CLOUD189_CONFIG_DIR`并指定一个存在的目录，例如linux下面可以这样指定
```shell
export CLOUD189_CONFIG_DIR=/Users/tickstep/Applications/cloud189/config
```

### 启动程序
直接启动进入交互命令行
```shell
[tickstep@MacPro ~]$ cloudpan189-go
提示: 方向键上下可切换历史命令.
提示: Ctrl + A / E 跳转命令 首 / 尾.
提示: 输入 help 获取帮助.
cloudpan189-go > 
```

### 查看帮助
```shell
cloudpan189-go > help
...
   天翼云盘:
     backup           备份文件或目录
     cd               切换工作目录
     cp               拷贝文件/目录
     download, d      下载文件/目录
     export           导出文件/目录元数据
     import           导入文件
     ls, l, ll        列出目录
     mkdir            创建目录
     mv               移动文件/目录
     pwd              输出工作目录
     rapidupload, ru  手动秒传文件
     rename           重命名文件
     rm               删除文件/目录
     share            分享文件/目录
     upload, u        上传文件/目录
     xcp              转存拷贝文件/目录，个人云和家庭云之间转存文件
...
```

### 登录

使用 `pc-login`（或别名 `login`）登录天翼云盘 PC 模式。登录成功后 token 自动缓存到 `~/.cloud189/pc_token_cache.json`，支持 token 过期自动续期。`GetActiveUser` 内置 stale session 检测，缓存失效时自动重新登录，不会 nil crash。

```shell
# 方式一：命令行传密码（pc-login 或 login 均可）
cloudpan189-go pc-login -u=138xxxxxx12 -p=your_password
cloudpan189-go login  -u=138xxxxxx12 -p=your_password    # 等价

# 方式二：密码文件
cloudpan189-go pc-login --password-file=/path/to/pass

# 方式三：环境变量（推荐，不暴露密码在进程参数中）
export CLOUD189_USERNAME=138xxxxxx12
export CLOUD189_PASSWORD=your_password
cloudpan189-go pc-login
```

凭证优先级：`--password` > `CLOUD189_PASSWORD` > `--password-file`（取第一行）

登录成功后输出账号名和 token 缓存路径。使用 `--info` 查看缓存状态（含过期倒计时），`--clear` 清除指定账号的缓存。

**注意**：`quota` 命令在 PC 模式下会显示"PC-mode 不支持 quota 查询（需要 Web cookie），请使用 Web 端登录查看配额"——这是预期行为（GetUserInfo 需要 SSO cookie，PC session 没有）。如需查看配额，请使用 Web 端登录。

**已移除的命令**：旧版 web 登录命令 `login`（非别名）、`logout`、`who`、`loglist`、`family`、`su` 已彻底移除。所有账号操作通过 `pc-login` + PC 命令完成。

### 查看文件列表
```shell
cloudpan189-go:/ tickstep$ ls
  #   文件大小       修改日期               文件(目录)          
   0         -  2023-03-31 00:04:59  同步盘/                    
   1         -  2023-03-31 00:04:59  我的图片/                  
   2         -  2023-03-31 00:04:59  我的音乐/                  
   3         -  2023-03-31 00:04:59  我的视频/                  
   4         -  2023-03-31 00:04:59  我的文档/                  
   5         -  2023-03-31 00:04:59  我的应用/                        
   6         -  2022-09-07 18:43:00  我的项目/                  
   7         -  2023-03-26 22:28:07  cdn/                       
   8         -  2023-04-02 11:00:27  我的资源/                  
   9   47.83KB  2020-05-23 09:24:02  512.png                   
  10   55.35KB  2020-05-23 09:26:47  wx-mini-app-logo.png    
        总: 103.18KB                       文件总数: 2, 目录总数: 9
----
```

### 下载文件
```shell
cloudpan189-go:/ tickstep$ download 512.png

[0] 提示: 当前下载最大并发量为: 5, 下载缓存为: 65536
[1] 加入下载队列: /我的图片/512.png

[1] ----
文件ID: 5150329025489514
文件名: 512.png
文件类型: 文件
文件路径: /我的图片/512.png

[1] 准备下载: /我的图片/512.png
[1] 将会下载到路径: /Users/tickstep/Downloads/761169075/我的图片/512.png

[1] 下载开始


[1] 下载完成, 保存位置: /Users/tickstep/Downloads/761169075/我的图片/512.png
[1] 检验文件有效性成功: /Users/tickstep/Downloads/761169075/我的图片/512.png

下载结束, 时间: 1.361s, 数据总量: 47.830078KB
cloudpan189-go:/ tickstep$ 
```
支持并发同时下载文件，默认并发数是5个文件，你可以通过config进行修改。同时支持文件过滤。

### 上传文件
```shell
cloudpan189-go:/ tickstep$ upload /Users/tickstep/Downloads/app.zip /tmp
2023-04-06 22:06:17 [1] 加入上传队列: /Users/tickstep/Downloads/app.zip
[1] 准备上传: /Users/tickstep/Downloads/app.zip=>/tmp/app.zip
[1] 检测秒传中, 请稍候...
[1] 秒传失败，开始正常上传文件
[1] ↑ 7.21MB/7.21MB 0B/s in 3s ................
[1] 上传文件成功, 保存到网盘路径: /tmp/app.zip
2023-04-06 22:06:23 [1] 文件上传结果：成功！  耗时 5.400578399s

上传结束, 时间: 5.4s, 总大小: 7.211734MB
cloudpan189-go:/ tickstep$ 
```
上传也支持并发，默认并发数是10个文件，你可以通过config进行修改。同时支持文件过滤。

### 创建分享链接
```shell
cloudpan189-go:/ tickstep$ share set /tmp/app.zip 
路径: /tmp/app.zip
链接: https://cloud.189.cn/t/UbqQnuEnyAJn（访问码：nq0c）
cloudpan189-go:/ tickstep$ 
```

### 签到
```shell
cloudpan189-go:/ tickstep$ sign
签到成功，获得37M空间
第1次抽奖成功: 天翼云盘50M空间
第2次抽奖成功: 天翼云盘50M空间
cloudpan189-go:/ tickstep$ 
```

## 更多命令

### 命令列表

```
   天翼云盘:
     backup           备份文件或目录
     cd               切换工作目录
     cp               拷贝文件/目录
     download, d      下载文件/目录
     export           导出文件/目录元数据
     import           导入文件
     ls, l, ll        列出目录
     mkdir            创建目录
     mv               移动文件/目录
     pwd              输出工作目录
     rapidupload, ru  手动秒传文件
     rename           重命名文件
     rm               删除文件/目录
     share            分享文件/目录
     upload, u        上传文件/目录
     xcp              转存拷贝文件/目录

   天翼云盘账号:
     pc-login, login  PC 模式登录（AppLogin + token 缓存）
     quota            获取配额（PC 模式下提示不支持）

   配置:
     config           显示和修改程序配置项

   PC 模式（单次执行，交互模式下读 token 缓存）:
     pc-ls            [PC] 列目录
     pc-mv            [PC] 移动文件/文件夹（--yes 强制门禁）
     pc-rm            [PC] 删除文件/文件夹（--yes 强制门禁）
     pc-mkdir         [PC] 创建子目录
```

### 交互式 CLI

不带参数运行进入交互模式：
```shell
./cloudpan189-go
cloudpan189-go > 
```

登录后前缀变为 `cloudpan189-go:<工作目录> <用户昵称>$ `。方向键上下切换历史命令，Ctrl+A/E 跳转首/尾。

**注意**：交互模式下 `pc-login` / `login` 登录后，所有常规命令（ls/cp/mv/rm/upload 等）自动使用 PC session，无需再走 web 登录路径。

### 已知修复的 Bug

| Bug | 说明 | 修复 |
|-----|------|------|
| rm 删除失败（个人云） | AppCreateBatchTask 硬编码 FamilySessionKey | batchTaskSessionKeys(familyId) helper |
| share s panic | `SharePrivate` 返回空列表，command 层仍访问 `ShareLinkList[0]` | API 库层空列表保护 + command 层安全 range（无 `[0]` 索引） |
| quota 登录超时 | GetUserInfo 需要 SSO cookie | 捕获 ApiCodeTokenExpiredCode，友好降级 |
| pipe 输入 crash | CmdLiner Pause/Resume nil | nil guard |
| nil pointer 风险 | getBatchTaskInfoList 无 nil guard | nil check |

详见质量报告：[docs/pc-cli-verification-2026-08-03.md](docs/pc-cli-verification-2026-08-03.md)

### 测试

```bash
# 全量测试
go test ./...

# 协议级测试（验证 SessionKey header 选择）
go test -v -run TestAppCreateBatchTask_HTTP ./local-libs/cloudpan189-api/cloudpan/

# E2E 测试（需要 CLOUD189_USERNAME/PASSWORD 环境变量）
export CLOUD189_USERNAME=138xxxxxx12
export CLOUD189_PASSWORD=your_password
go test -v -run TestE2E ./internal/command/

# Race detector
go test -race ./internal/...
```

# 常见问题
## 1 如何开启Debug调试日志
当需要定位问题，或者提交issue的时候抓取log，则需要开启debug日志。步骤如下：

### 第一步
Linux&MacOS   
命令行运行
```
export CLOUD189_VERBOSE=1
```

Windows   
不同版本会有些许不一样，请自行查询具体方法   
设置示意图如下：
![](./assets/images/win10-env-debug-config.png)

### 第二步
打开cloudpan189-go命令行程序，任何云盘命令都有类似如下日志输出
![](./assets/images/debug-log-screenshot.png)

## 2 网络问题解决方案

### 编译时依赖下载失败

**症状：**
```
go: downloading github.com/xxx/xxx@v1.x.x
dial tcp 142.251.34.209:443: connectex: A connection attempt failed...
```

**原因：** 默认使用 Go 官方代理 `proxy.golang.org`，国内访问不稳定。

**解决方案：**
```powershell
# Windows PowerShell
$env:GOPROXY="https://goproxy.cn,direct"

# Linux/macOS
export GOPROXY="https://goproxy.cn,direct"
```

### Go 安装包下载失败

**症状：**
```
winget install GoLang.Go
InternetOpenUrl() failed. 0x80072ee7 : unknown error
```

**原因：** `go.dev` 官方站点在国内访问受限。

**解决方案：** 使用国内镜像下载 MSI 安装包：
```powershell
# 中科大镜像（推荐）
curl -L -o go1.22.0.windows-amd64.msi https://mirrors.ustc.edu.cn/golang/go1.22.0.windows-amd64.msi
msiexec /i go1.22.0.windows-amd64.msi /quiet /norestart
```

### 天翼云盘登录 IP 校验失败

**症状：**
```
{"errorCode":"InvalidSessionKey","errorMsg":"check ip error - curIp=xxx, cookiesIp=xxx"}
```

**原因：** 天翼云盘 SessionKey 绑定登录时的 IP，IPv4/IPv6 切换或网络变化会导致校验失败。

**解决方案：** 本修复版已自动切换为 AppToken 模式，绕过 IP 校验限制。如仍失败，请确保网络环境稳定。

### 验证 Go 环境配置

```bash
# 查看所有 Go 环境变量
go env

# 关键变量检查
go env GOPROXY   # 应为国内镜像
go env GOCACHE   # 编译缓存目录
go env GOPATH    # 依赖包目录
```

# 交流反馈
- 原版仓库: [tickstep/cloudpan189-go](https://github.com/tickstep/cloudpan189-go)
- 本修复版仓库: [nawenyu139/cloudpan189-go-revive](https://gitcode.com/nawenyu139/cloudpan189-go-revive)
- 质量改进报告: [cloudpan189-go-revive_质量改进实施总结与质量报告](https://gitcode.com/nawenyu139/cloudpan189-go-revive)
- 提交issue: [原版issues页面](https://github.com/tickstep/cloudpan189-go/issues)

# 版本历史

## v0.1.3+revive (2026-08-13)
- `login` 命令恢复为 `pc-login` 的别名（前向兼容）
- BUG-1~5 修复 + 系统性同类模式清除（5 文件）
- `AppCreateBatchTask` 扩展支持 COPY/MOVE
- HTTP 协议级测试 7 + 单元测试 9 + 调用契约测试 4 + E2E 骨架 4
- PC token 缓存 + stale session fallback
- 旧 web 登录命令彻底移除

**版本说明**：本修复版基于原版 `v0.1.3` 功能建立，二进制版本号仍继承上游（无独立 release tag）。建议从源码编译以获取 PC-mode 登录与 BUG 修复。仓库 HEAD：

| 标记 | 含义 |
|------|------|
| `v0.1.3+revive` | 本修复版功能基线（2026-08-13） |
| 源码编译 | 始终为最新修复（推荐，见"从源码编译"章节） |

## v0.1.3 (原版)
- 原版功能

# 鸣谢
本项目大量借鉴了以下相关项目的功能&成果
> [iikira/BaiduPCS-Go](https://github.com/iikira/BaiduPCS-Go)
> [Aruelius/cloud189](https://github.com/Aruelius/cloud189)

---

<!-- en -->

# About
CLI client for China Telecom Cloud Drive (revived edition) — PC-mode login system with token caching & auto-refresh, personal/family cloud operations, HTTP protocol-level test protection.

Implemented in Go. A CLI client for Cloud Drive that emulates Linux shell file-management commands.

**This repo is the revived edition (cloudpan189-go-revive). It fixes the login failures caused by Cloud Drive API changes and fully rebuilds the PC-mode login & operations system.**

## Fixes & Improvements

### Original Issues
The original `cloudpan189-go` could no longer match the new login page format after Cloud Drive changed its login API, causing `panic: runtime error: index out of range`. The old web login path (`COOKIE_LOGIN_USER` cookie) is dead — every command that spoke the web protocol (`login`/`logout`/`who`/`family`/`su`) stopped working.

### Fixes in This Edition
1. **Fixed the `AppLogin` regex** to match the new login page, with safety guards that prevent the crash
2. **AppToken mode** (SessionKey/SessionSecret) bypasses the SessionKey IP-binding restriction
3. **PC-mode login system**: `pc-login` (alias `login`) is the only login entry point, built on `cloudpan.AppLogin` + token cache
4. **PC token cache**: login caches tokens to `~/.cloud189/pc_token_cache.json` with automatic renewal before expiry
5. **Stale session detection & fallback**: `GetActiveUser`/`GetActivePanClient` detect expired sessions and fall back to the PC cache, avoiding nil crashes
6. **Bug fixes** (5 from real NAS testing + systematic clearance of similar patterns):
   - BUG-2: `AppCreateBatchTask` hardcoded FamilySessionKey → new `batchTaskSessionKeys(familyId)` helper keys by familyId
   - BUG-3: `SharePrivate` empty-list panic → API-layer guard + safe range (no `ShareLinkList[0]` access)
   - BUG-1: quota shows "login timeout" → catch `ApiCodeTokenExpiredCode`, print a PC-mode friendly message
   - BUG-4: pipe-input crash → nil guard on `Pause()`/`Resume()`
   - BUG-5: nil-pointer risk → nil guard in `getBatchTaskInfoList`
   - **Systematic cleanup**: upload.go / backup.go / import_file.go / upload_task_unit.go / cp_mv.go all switched to `AppCreateBatchTask`
   - `AppCreateBatchTask` extended to support COPY/MOVE
7. **Rebuilt test suite**: 7 HTTP-level httptest cases, 9 unit tests, 4 caller-contract tests, 4 E2E skeletons (skip-if-no-creds), stale-fallback tests, pc-login display tests, upload XML error-handling tests
8. **Legacy login commands removed**: `login`/`logout`/`loglist`/`who`/`family`/`su` are gone (superseded by `pc-login` + PC commands)

## PC-mode Login & Operations

### Login: `pc-login` (alias `login`)

`pc-login` is the only login entry point (legacy web login commands are removed). After login, tokens are cached to `~/.cloud189/pc_token_cache.json`; all PC commands read the cache first and auto-renew before expiry. `GetActiveUser`/`GetActivePanClient` have built-in stale-session detection and re-login on cache miss — no nil crash.

```shell
# Option 1: pass password on the command line
cloudpan189-go pc-login -u=138xxxxxx12 -p=your_password

# Option 2: password file
cloudpan189-go pc-login -u=138xxxxxx12 --password-file=/path/to/pass

# Option 3: env vars (recommended — keeps password out of process args)
export CLOUD189_USERNAME=138xxxxxx12
export CLOUD189_PASSWORD=your_password
cloudpan189-go pc-login

# Forward-compat alias: login == pc-login
cloudpan189-go login -u=138xxxxxx12 -p=your_password
```

Credential priority: `--password` > `CLOUD189_PASSWORD` > `--password-file` (first line).

On success the account name and token cache path are printed. Use `--info` to view cache status (with expiry countdown), `--clear` to clear a specific account's cache.

**Note**: The `quota` command in PC mode prints "PC-mode does not support quota queries (needs Web cookie), please log in via the Web UI" — this is expected (`GetUserInfo` needs an SSO cookie that a PC session lacks).

## Features
1. Multi-platform: Windows, macOS, Linux, Android, iOS
2. Multi-account support
3. Seamless personal-cloud / family-cloud switching
4. Import/export for fast backup (export) and restore (import) — useful for cross-cloud-drive file migration
5. [Download](docs/manual.md) multiple files/dirs with resume and parallel per-file downloads
6. [Upload](docs/manual.md) multiple files/dirs

## Testing

```bash
# Full test suite
go test ./...

# Protocol-level (verifies SessionKey header selection)
go test -v -run TestAppCreateBatchTask_HTTP ./local-libs/cloudpan189-api/cloudpan/

# E2E (needs CLOUD189_USERNAME/PASSWORD env vars)
export CLOUD189_USERNAME=138xxxxxx12
export CLOUD189_PASSWORD=your_password
go test -v -run TestE2E ./internal/command/

# Race detector
go test -race ./internal/...
```

## Fixed Bugs (English)

| Bug | Description | Fix |
|-----|-------------|-----|
| rm fails (personal cloud) | AppCreateBatchTask hardcoded FamilySessionKey | batchTaskSessionKeys(familyId) helper |
| share s panic | empty ShareLinkList, command accessed `[0]` | API-layer guard + safe range |
| quota login timeout | GetUserInfo needs SSO cookie | catch ApiCodeTokenExpiredCode, friendly degrade |
| pipe-input crash | CmdLiner Pause/Resume nil | nil guard |
| nil-pointer risk | getBatchTaskInfoList no nil guard | nil check |

## FAQ

### 1. Enabling debug logging
Set `CLOUD189_VERBOSE=1` and run any cloud command — debug logs appear.

### 2. Cloud Drive login IP-check failure
Symptom: `InvalidSessionKey ... check ip error`. Cause: SessionKey is bound to the login IP; IPv4/IPv6 switches break it. Solution: this revived edition automatically uses AppToken mode to bypass the IP check. If it still fails, keep the network stable.

### 3. Build dependency download fails
Symptom: `dial tcp ... connectex: Connection timed out`. Cause: default `proxy.golang.org` is unreachable in some regions. Solution: `export GOPROXY="https://goproxy.cn,direct"`.

---
English version translated from the Chinese README above. For detail beyond the summary here, refer to the corresponding Chinese sections.
