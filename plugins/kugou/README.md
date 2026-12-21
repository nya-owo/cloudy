# Cloudy · 酷狗音乐

第三方音源插件 v1.5.1，使用酷狗音乐的账号、个人歌单、首页、搜索、曲库、播放和歌词接口。运行时只需配套的 Cloudy，无需另启服务。

## 试用

1. 在支持音源插件的 Cloudy 中打开「设置 › 插件 › 添加插件…」，选择 ZIP 文件或含有 `plugin.json` 的文件夹。
2. 在左上方将当前音源切换到「酷狗音乐」，首页会显示酷狗的热门歌单和精选歌单。搜索「周深 Rubia」可试播《Rubia》。
3. 如需登录，点侧栏底部的「登录酷狗音乐」，也可以从「设置 › 账号」进入。直接用酷狗音乐 App 扫描 Cloudy 里的二维码，在手机确认后自动进入账号。切换平台会显示对应平台的账号和首页。
4. 登录后在左栏查看头像、昵称、「我喜欢」、自建歌单和收藏的歌单。原先已登录的账号会沿用已有会话。账号资料暂时无法加载时仍会显示本地昵称。
5. 各平台共用「设置 › 播放 › 播放音质」这一项，分别保存选择。酷狗支持标准、高品质、无损、Hi-Res、蝰蛇全景声和蝰蛇超清。播放器将全景声的 5.1 声道混合为立体声。所选版本不可用时回落到普通版本，播放菜单显示实际取得的音质。
6. 酷狗只返回歌单内文件编号的条目会保留原位置，标为「歌曲暂不可用」。

Cloudy 1.5.5-preview.4 可安装插件。原生扫码框、切换音源、个人曲库和音质选择需要支持多音源账号及二维码图片的 Cloudy 版本。

## 功能和限制

- 在左下角点击昵称，选择「我的主页」。这里显示酷狗头像、关注数、粉丝数和平台返回的个人签名。资料暂时不可用时仍可浏览和搜索歌单。
- 支持单曲、歌手、专辑、公开歌单搜索和原生歌单分类，搜索联想中的歌手可直接打开。歌手页的最新歌曲和专辑支持翻页。
- 支持查看本人歌单、每日推荐、排行榜、最近播放、收藏专辑、关注的歌手、播客及分集。私人 FM 可切换「推荐」和「小众」。歌曲百科、进度条副歌标记和喜欢人数随平台数据展示。
- 登录后可以从「每日推荐」打开「历史日推」，日期与歌曲均由酷狗提供。首页日历可以翻到「风格推荐」，同一分类可多选，确认后按账号记在本机。接口参考 KuGouMusicApi 的[历史日推](https://github.com/MakcRe/KuGouMusicApi/blob/main/module/everyday_history.js)和[风格推荐](https://github.com/MakcRe/KuGouMusicApi/blob/main/module/everyday_style_recommend.js)。
- 歌曲百科也会读取酷狗推荐的定时歌词中的作词、作曲、编曲等署名。只采纳标有角色的行，核对版本和时长后显示。
- 支持红心、新建私有歌单、增删本人歌单中的歌曲、普通自建歌单改名和删除、收藏或取消收藏公开歌单与专辑、关注或取消关注歌手。默认收藏允许增删歌曲。系统歌单不允许改名和删除。
- 普通自建歌单返回完整版本和曲目编号时可拖动排序。重复录音按歌单中的文件编号区分。收藏歌单按创建者的公开编号读取，取消收藏仅移除本人曲库里的关联。
- 以上写操作仅在模拟服务上验证，会改变当前账号的数据。改名、排序、删除、修改收藏和关注会重新读取对应列表核对结果。若显示失败或结果不明，先刷新再操作。改名、排序、删除、取消收藏和歌手关注需要配套宿主提供的 `host.crypto.aesCbcEncrypt` 和 `host.crypto.rsaPkcs1Encrypt`。
- 歌曲评论显示最新、平台提供的热评和地区。登录后也能打开带评论区编号的专辑及公开歌单评论。发表、点赞、取消点赞和确认删除本人评论会改动当前账号。提交结果不明时请先刷新核实。写操作仅经过模拟服务验证。请求参数参考 KuGouMusicApi 的[专辑评论](https://github.com/MakcRe/KuGouMusicApi/blob/main/module/comment_album.js)、[歌单评论](https://github.com/MakcRe/KuGouMusicApi/blob/main/module/comment_playlist.js)和[评论操作](https://github.com/MakcRe/KuGouMusicApi/blob/main/module/_comment.js)。
- 游客可以播放开放的整曲，已知需要会员权益的歌曲会置灰。能否播放取决于平台版权、地区和账号权限。插件读取 LRC 及响应附带的译文、罗马音。开启「其他来源逐字歌词」后，Cloudy 会按录音标识和歌曲信息寻找匹配版本。暂未接入离线下载。
- 插件只在手机确认后将酷狗的账号、昵称与会话写入 `host.secrets`。登录会话用于酷狗播放服务和酷狗网关 `gateway.kugou.com` 的个人资料、曲库、播放权益及评论等请求。会员状态通过 `kugouvip.kugou.com` 只读查询，评论点赞使用 `mlike.kugou.com`。不会将登录会话发给音频 CDN。
- 头像和个人歌单目录只在运行期间缓存。退出登录会清除缓存和保存的会话。设备标识单独保存在插件数据目录。若会话已失效请退出后重新扫码。

## 开发

音质名称与服务字段可参考 [KuGouMusicApi 的接口类型](https://github.com/MakcRe/KuGouMusicApi/blob/main/interface.d.ts)。蝰蛇音质仅在曲库中有独立录音版本且平台返回相同文件时标注。

从本目录执行 `node --test test/*.test.mjs` 可运行离线测试。安装包根目录包含 `plugin.json`、`index.js`、 `README.md`、`LICENSE` 和 `THIRD_PARTY_LICENSE`。请勿加入任何个人账号数据。

参考 [Cloudy 插件规范](https://github.com/nya-owo/cloudy/blob/main/docs/plugins.zh-CN.md) 和 [官方网易云插件](https://github.com/nya-owo/cloudy-netease)。采用 AGPL-3.0 许可证。本插件与酷狗音乐无隶属关系。


扫码登录与网关请求改编自 [dddaniel1/mygo-plugin-kugou](https://github.com/dddaniel1/mygo-plugin-kugou/tree/96e9b7669f7acb17be33bd2dacc5f3509b3941e8)。账号资料和云歌单参考了 [bitbyte404/mygo-music-kugou-lite](https://github.com/bitbyte404/mygo-music-kugou-lite/tree/37b57081636e45f497f48e095801fbaa97310339) 的标准版客户端及 [craigary/mygo-music-kugou-lite](https://github.com/craigary/mygo-music-kugou-lite/tree/f06eae15d792684211d6d6c83a124ea21e5cebde)。以上代码依照 MIT 许可证使用，版权声明见 [THIRD_PARTY_LICENSE](THIRD_PARTY_LICENSE)。
