<p align="center">
  <img src="icon/icon.png" alt="Prep9" width="96" height="96" />
</p>

<h1 align="center">Prep9</h1>

<p align="center">
  轻量、专注的雅思机考练习与复盘桌面客户端，支持 macOS 与 Windows。
</p>

<p align="center">
  <a href="./README.md">English</a> · <b>简体中文</b>
</p>

<p align="center">
  <a href="https://github.com/jiayx/prep9/releases">下载安装包</a> ·
  <a href="#如何导入题库">导入题库</a> ·
  <a href="./PACK_FORMAT.md">题库格式说明</a>
</p>

---

## 界面预览

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/library.png" alt="Test Library" width="100%" /><br/>
      <sub><b>题库列表（Test Library）</b></sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/store.png" alt="Pack Store" width="100%" /><br/>
      <sub><b>题库商店（Pack Store）</b></sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/exam.png" alt="Exam Interface" width="100%" /><br/>
      <sub><b>沉浸式机考界面（阅读分屏 / 高亮批注）</b></sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/review.png" alt="Reading Review" width="100%" /><br/>
      <sub><b>复盘解析（题号双向定位 / 证据句高亮）</b></sub>
    </td>
  </tr>
</table>

## 核心功能

- **高度还原官方机考体验**：左右分屏阅读与写作、倒计时提醒、底部题号导航、三档字号与高对比度护眼主题，贴近真实考场操作习惯。
- **完整题型支持**：覆盖单选、多选、判断（TFNG / YNNG）、填空、表格匹配，以及支持鼠标拖拽的段落标题匹配（List of Headings）与摘要选词填空。
- **高亮与笔记批注**：划词即可添加高亮或写笔记，支持多重高亮叠加显示，右侧抽屉集中管理所有笔记。
- **高效复盘与精听**：
  - **双向定位**：点击解析里的「定位原文」直接跳转到对应段落并高亮证据句；点击原文中的题号徽章也可反向定位到对应解析。
  - **结构化解析**：按定位、原文证据、译文与解析分层排版，复盘一目了然。
  - **听力精听**：支持 `0.85x–1.25x` 变速不变调播放、点击句首时间戳跳转，以及随音频同步高亮的原文精听。
- **轻巧离线使用**：无需依赖浏览器内核，启动迅速、占用极低，题库下载后全程离线做题，进度自动保存。

## 下载安装

前往 [GitHub Releases](https://github.com/jiayx/prep9/releases) 下载对应版本：

- **macOS（Apple Silicon / Intel 通用）**：下载 `prep9-*-macos-universal.dmg`，双击打开后将 `Prep9.app` 拖入「应用程序」文件夹即可。
  > 首次打开若提示「已损坏」或「无法验证开发者」，在终端执行一次：
  > ```bash
  > xattr -cr "/Applications/Prep9.app"
  > ```
- **Windows 免安装版**：下载 `prep9-*-windows-amd64-portable.exe`，双击直接运行（题库与记录自动保存在 `%APPDATA%\prep9`）。
- **Windows 安装包**：下载 `prep9-*-windows-amd64-setup.exe`，按向导完成安装。

## 如何导入题库

Prep9 支持以下两种方式自由添加和管理题库：

### 方式一：在 Pack Store 订阅题库源（推荐）
1. 打开左侧 **Pack Store**，点击右上角 **Sources**；
2. 在底部输入框粘贴题库源地址（`catalog.json` 链接或本地文件路径）并点击 **Add Source**；
3. 按 `Part` / `高低频` / `月份` 筛选并一键下载，完成后即可在 **Library** 开始练习。

> **示例公开阅读题库源**：
> ```text
> https://github.com/jiayx/prep9/releases/download/packs-ielts-practice/catalog.json
> ```

### 方式二：导入本地 `.zip` 题库包
- 直接将本地 `.zip` / `.ielts` 题库包**拖拽到 Prep9 窗口内**即可自动导入；
- 或在 **Test Library** 点击右上角 **+ Import .zip** 手动选择文件导入。

如需制作自己的题库包或搭建题库源，请参考 [PACK_FORMAT.md](./PACK_FORMAT.md)。

## 本地运行（开发者）

```bash
go test ./...
go tool mygo dev
```
