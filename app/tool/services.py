#!/usr/bin/env python3
"""Makes core/lists/services.txt and service_names.txt anew, see core/lists/README.md. Needs only Python 3.9."""

import io
import pathlib
import re
import tarfile
import urllib.request

LISTS = pathlib.Path(__file__).parent.parent / "core" / "lists"
SOURCE = "https://github.com/v2fly/domain-list-community/archive/refs/heads/master.tar.gz"
TELEGRAM = "https://core.telegram.org/resources/cidr.txt"

# id | kind | name | what to open to see whether it works, ~ for an address that only has to answer | lists of the source, and
# our own names (those with a dot). A name that two services have belongs to the first of them.
SERVICES = """
youtube | video | YouTube | www.youtube.com ~redirector.googlevideo.com/report_mapping | youtube
netflix | video | Netflix | www.netflix.com | netflix
twitch | video | Twitch | www.twitch.tv | twitch
kick | video | Kick | kick.com | kick
vimeo | video | Vimeo | vimeo.com | vimeo
dailymotion | video | Dailymotion | www.dailymotion.com | dailymotion
disney | video | Disney+ | www.disneyplus.com | disney bamtech hotstar
hbo | video | HBO Max | www.hbomax.com | hbo
primevideo | video | Prime Video | www.primevideo.com | primevideo
hulu | video | Hulu | www.hulu.com | hulu
appletv | video | Apple TV | tv.apple.com | apple-tvplus
discoveryplus | video | discovery+ | www.discoveryplus.com | discoveryplus
crunchyroll | video | Crunchyroll | www.crunchyroll.com | crunchyroll.com vrv.co
dazn | video | DAZN | www.dazn.com | dazn
pluto | video | Pluto TV | pluto.tv | plutotv
tubi | video | Tubi | tubitv.com | tubi
plex | video | Plex | www.plex.tv | plex
rutube | video | RUTUBE | rutube.ru | rutube
kinopoisk | video | Кинопоиск | www.kinopoisk.ru | kinopoisk
okko | video | Okko | okko.tv | okko
ivi | video | Иви | www.ivi.ru | ivi.ru ivi.tv
wink | video | Wink | wink.ru | wink
bilibili | video | bilibili | www.bilibili.com | bilibili bilibili-cdn bilibili2
iqiyi | video | iQIYI | www.iq.com | iqiyi
youku | video | Youku | www.youku.com | youku
spotify | music | Spotify | open.spotify.com | spotify
applemusic | music | Apple Music | music.apple.com | apple-music
soundcloud | music | SoundCloud | soundcloud.com | soundcloud
deezer | music | Deezer | www.deezer.com | deezer
tidal | music | TIDAL | tidal.com | tidal
bandcamp | music | Bandcamp | bandcamp.com | bandcamp
yandexmusic | music | Яндекс Музыка | music.yandex.ru | music.yandex.ru music.yandex.com music.yandex.net
steam | games | Steam | store.steampowered.com steamcdn-a.akamaihd.net/client/installer/SteamSetup.exe | steam
epicgames | games | Epic Games | www.fortnite.com ~download.epicgames.com | epicgames epicgames-download1.akamaized.net
battlenet | games | Battle.net | www.blizzard.com | blizzard
activision | games | Activision | www.activision.com | activision
playstation | games | PlayStation | www.playstation.com | playstation
xbox | games | Xbox | www.xbox.com | xbox
minecraft | games | Minecraft | www.minecraft.net | mojang
nintendo | games | Nintendo | www.nintendo.com | nintendo
ea | games | EA | www.ea.com | ea
ubisoft | games | Ubisoft | www.ubisoft.com | ubisoft
riot | games | Riot Games | www.riotgames.com | riot
rockstar | games | Rockstar Games | www.rockstargames.com | rockstar gamedownloads-rockstargames-com.akamaized.net
gog | games | GOG | www.gog.com | gog cdprojekt
roblox | games | Roblox | www.roblox.com | roblox
hoyoverse | games | HoYoverse | www.hoyoverse.com | hoyoverse
wargaming | games | Wargaming | worldoftanks.eu | wargaming
lesta | games | Леста Игры | tanki.su | lesta.ru tanki.su wotblitz.ru korabli.su lestagame.ru
gaijin | games | Gaijin | warthunder.com | gaijin
supercell | games | Supercell | supercell.com | supercell
garena | games | Garena | www.garena.com | garena
tarkov | games | Escape from Tarkov | www.escapefromtarkov.com | escapefromtarkov
pubg | games | PUBG | www.pubg.com | pubg
faceit | games | FACEIT | www.faceit.com | faceit
itchio | games | itch.io | itch.io | itchio
humble | games | Humble Bundle | www.humblebundle.com | humblebundle
curseforge | games | CurseForge | www.curseforge.com | curseforge
nexusmods | games | Nexus Mods | www.nexusmods.com | nexusmods
appleupdates | updates | Apple updates | gdmf.apple.com/v2/pmv ~swcdn.apple.com | apple-update
appstore | updates | App Store | apps.apple.com | apps.apple.com itunes.apple.com apps.mzstatic.com iosapps.itunes.apple.com osxapps.itunes.apple.com
googleplay | updates | Google Play | play.google.com ~dl.google.com | google-play android gvt1.com dl.google.com
windowsupdate | updates | Windows Update | www.catalog.update.microsoft.com | windowsupdate.com update.microsoft.com delivery.mp.microsoft.com dsp.mp.microsoft.com
ubuntu | updates | Ubuntu | archive.ubuntu.com/ubuntu/ls-lR.gz | ubuntu launchpad snapcraft
debian | updates | Debian | deb.debian.org/debian/README.mirrors.txt www.debian.org | debian
fedora | updates | Fedora | fedoraproject.org | fedora
archlinux | updates | Arch Linux | archlinux.org | archlinux
flathub | updates | Flathub | flathub.org | flatpak flathub.org
homebrew | updates | Homebrew | formulae.brew.sh | homebrew
nvidia | updates | NVIDIA | www.nvidia.com | nvidia
xiaomi | updates | Xiaomi | www.mi.com | xiaomi
samsung | updates | Samsung | www.samsung.com | samsung
huawei | updates | Huawei | www.huawei.com | huawei
icloud | clouds | iCloud | www.icloud.com | icloud
googledrive | clouds | Google Drive | drive.google.com | googledrive.com drive.google.com drive.usercontent.google.com docs.google.com
googlephotos | clouds | Google Photos | photos.google.com | googlephotos.com photos.google.com photos.googleapis.com photoslibrary.googleapis.com
onedrive | clouds | OneDrive | onedrive.live.com | onedrive
dropbox | clouds | Dropbox | www.dropbox.com | dropbox
mega | clouds | MEGA | mega.io | mega
terabox | clouds | TeraBox | www.terabox.com | terabox
yandexdisk | clouds | Яндекс Диск | disk.yandex.ru | disk.yandex.ru disk.yandex.com disk.yandex.net yadi.sk
synology | clouds | Synology | www.synology.com | synology
facebook | social | Facebook | www.facebook.com | facebook messenger
instagram | social | Instagram | www.instagram.com | instagram
threads | social | Threads | www.threads.com | threads
twitter | social | X (Twitter) | x.com | twitter x
tiktok | social | TikTok | www.tiktok.com | tiktok
reddit | social | Reddit | www.reddit.com | reddit
pinterest | social | Pinterest | www.pinterest.com | pinterest
linkedin | social | LinkedIn | www.linkedin.com | linkedin
snapchat | social | Snapchat | www.snapchat.com | snap
bluesky | social | Bluesky | bsky.app | bluesky
tumblr | social | Tumblr | www.tumblr.com | tumblr
quora | social | Quora | www.quora.com | quora
patreon | social | Patreon | www.patreon.com | patreon
vk | social | ВКонтакте | vk.com | vk vkvideo.ru
ok | social | Одноклассники | ok.ru | ok
dzen | social | Дзен | dzen.ru | dzen
xiaohongshu | social | Xiaohongshu | www.xiaohongshu.com | xiaohongshu
telegram | messengers | Telegram | telegram.org ~web.telegram.org | telegram
whatsapp | messengers | WhatsApp | www.whatsapp.com ~web.whatsapp.com | whatsapp
signal | messengers | Signal | signal.org ~chat.signal.org | signal
discord | messengers | Discord | discord.com ~gateway.discord.gg | discord
viber | messengers | Viber | www.viber.com | viber
line | messengers | LINE | www.line.me | line
kakao | messengers | KakaoTalk | www.kakaocorp.com | kakao
wechat | messengers | WeChat | www.wechat.com | wechat.com weixin.com weixin.qq.com weixin.qq.com.cn servicewechat.com
max | messengers | MAX | max.ru | max.ru oneme.ru
zoom | messengers | Zoom | www.zoom.com | zoom
teams | messengers | Microsoft Teams | teams.microsoft.com | microsoftteams.com teams.microsoft.com teams.live.com teams.cdn.office.net skype.com skypeassets.com
slack | messengers | Slack | slack.com | slack
googlemeet | messengers | Google Meet | meet.google.com | meet.google.com meet.new hangouts.google.com
chatgpt | ai | ChatGPT | chatgpt.com | openai
claude | ai | Claude | claude.ai | anthropic
gemini | ai | Gemini | gemini.google.com | google-gemini google-deepmind
grok | ai | Grok | grok.com | xai
perplexity | ai | Perplexity | www.perplexity.ai | perplexity
copilot | ai | Microsoft Copilot | copilot.microsoft.com | copilot.com copilot.microsoft.com copilot.cloud.microsoft
githubcopilot | ai | GitHub Copilot | github.com/features/copilot | github-copilot
cursor | ai | Cursor | cursor.com | cursor
deepseek | ai | DeepSeek | www.deepseek.com | deepseek
huggingface | ai | Hugging Face | huggingface.co | huggingface
midjourney | ai | Midjourney | www.midjourney.com | midjourney.com
elevenlabs | ai | ElevenLabs | elevenlabs.io | elevenlabs
github | work | GitHub | github.com | github
gitlab | work | GitLab | about.gitlab.com | gitlab
docker | work | Docker | www.docker.com ~registry-1.docker.io/v2/ | docker
npm | work | npm | registry.npmjs.org/react | npmjs
notion | work | Notion | www.notion.com | notion
figma | work | Figma | www.figma.com | figma
canva | work | Canva | www.canva.com | canva
adobe | work | Adobe | www.adobe.com | adobe
jetbrains | work | JetBrains | www.jetbrains.com | jetbrains
wikipedia | work | Wikipedia | www.wikipedia.org | wikimedia
akamai | cdn | Akamai | - | akamai
cloudflare | cdn | Cloudflare | - | cloudflare cloudflare-ipfs
fastly | cdn | Fastly | - | fastly
aws | cdn | Amazon Web Services | - | aws
azure | cdn | Microsoft Azure | - | azure cloudapp.net windows.net a-msedge.net b-msedge.net c-msedge.net dc-msedge.net l-msedge.net s-msedge.net t-msedge.net trafficmanager.net
googlecloud | cdn | Google Cloud | - | firebase blogspot appspot.com run.app cloudfunctions.net storage.googleapis.com commondatastorage.googleapis.com web.app withgoogle.com
othercdn | cdn | CDN | - | category-cdn-!cn cdn77 limelight stackpath imgix jsdelivr quantil pagecdn cdnvideo.ru cdnetworks.net cdngslb.com edgecastcdn.net kxcdn.com ngenix.net selcdn.ru selstorage.ru cdn.ampproject.org unpkg.com
google | common | Google | www.google.com | google
apple | common | Apple | www.apple.com | apple itunes apple-podcasts
microsoft | common | Microsoft | www.microsoft.com | microsoft bing msn
yandex | common | Яндекс | ya.ru yandex.ru | yandex
mailru | common | Mail.ru | mail.ru | mailru-group
amazon | common | Amazon | www.amazon.com | amazon
aliexpress | common | AliExpress | www.aliexpress.com | aliexpress.com aliexpress.ru aliexpress.us aliexpress-media.com ae01.alicdn.com
yahoo | common | Yahoo | www.yahoo.com | yahoo
"""

NAME = re.compile(r"[a-z0-9_-]+(\.[a-z0-9_-]+)+")


def load(url: str) -> bytes:
    with urllib.request.urlopen(url, timeout=120) as answer:
        return answer.read()


def lists() -> "dict[str, set[str]]":
    """The names of every list, without those that work only in China, advertising and measuring."""
    found = {}
    with tarfile.open(fileobj=io.BytesIO(load(SOURCE))) as archive:
        for file in archive:
            folder, name = pathlib.PurePath(file.name).parts[-2:] if file.isfile() else ("", "")
            if folder != "data":
                continue
            names = found[name] = set()
            for line in archive.extractfile(file).read().decode().splitlines():
                words = line.split("#")[0].split()
                if words and not {"@cn", "@ads", "@telemetry"} & set(words[1:]):
                    one = words[0].removeprefix("domain:").removeprefix("full:")
                    if NAME.fullmatch(one):
                        names.add(one)
    return found


def main() -> None:
    source = lists()
    services, owner = [], {}
    for line in SERVICES.strip().splitlines():
        id_, kind, name, pages, words = (part.strip() for part in line.split("|"))
        for word in words.split():
            for one in [word] if "." in word else source[word]:
                owner.setdefault(one, id_)
        services.append([id_, kind, name, "" if pages == "-" else pages, ""])
    networks = [n for n in load(TELEGRAM).decode().split() if ":" not in n]
    next(s for s in services if s[0] == "telegram")[4] = " ".join(networks)

    def parent(name: str) -> "str | None":
        """The service of the nearest zone around a name."""
        while "." in name:
            name = name.split(".", 1)[1]
            if name in owner:
                return owner[name]
        return None

    names = sorted(n for n, id_ in owner.items() if parent(n) != id_)
    (LISTS / "services.txt").write_text("".join("|".join(s) + "\n" for s in services))
    (LISTS / "service_names.txt").write_text("".join(f"{n} {owner[n]}\n" for n in names))
    for id_, *_ in services:
        print(id_, sum(owner[n] == id_ for n in names))


if __name__ == "__main__":
    main()
