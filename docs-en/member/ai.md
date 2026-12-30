# AI assistant

If you have an AI assistant, it can set the VPN up for you: see what takes the traffic, decide what does not need the VPN, find out
why a site does not open. You need the app on Windows, macOS or Linux: the command `vpnhub` comes with it, and the assistant does
everything through that.

## How to begin {#start}

Everything is in the app: Settings → AI assistant. There are three ways, choose by the assistant that you have.

### It runs commands {#terminal}

That is Claude Code, Codex, opencode, extensions of VS Code and others, also with a model on your own computer. There is nothing to
set up, tell it:

> Run `vpnhub ai` and help me with the VPN.

`vpnhub ai` prints the instructions for it: how to see the state, how a site finds its way, how to propose changes and how to take
them back. They always fit your version of the app.

### It is a program with a chat {#programs}

Claude Desktop, LM Studio, Cursor and Jan are connected instead. Turn the program on in "AI assistant", or with a command:

```console
$ vpnhub assistants
Program         In commands
Claude Desktop  claude       not connected
LM Studio       lmstudio     not connected
$ vpnhub assistants connect lmstudio
LM Studio: connected
```

Add `--read-only` when the assistant should only look and advise. The former settings of the program stay next to it, in a file with
`.before-vpnhub` at the end, and `vpnhub assistants disconnect` takes the connection away. The model has to be able to use tools, LM
Studio marks such models with a hammer.

Give another program that understands MCP the command `vpnhub` with the argument `mcp`. This also suits the assistants in a terminal,
though `vpnhub ai` is enough for them:

```console
$ claude mcp add --scope user vpnhub -- vpnhub mcp
$ codex mcp add vpnhub -- vpnhub mcp
```

The program starts the server itself, and only while it needs it. No port is opened.

### It is a chat in a browser {#chat}

Press "Copy the question" in "AI assistant", paste it into the chat and add what you need. Put the answer into "Paste the answer":
the app shows what changes and does it when you press the button. In a terminal `vpnhub ai --chat` and `vpnhub plan -` do the same.

### What to ask for {#ask}

Ask in your own words:

- "See what takes most of the traffic, and let what opens anyway go past the VPN."
- "The site of my bank does not open, find out why."
- "Everything is slow, find the reason."
- "Set the VPN up for work: these sites through Warsaw, the rest as usual."

To give it something to look at, turn on the counting of traffic: `vpnhub settings count-traffic on`. After a day or two you see how
much every service has taken.

## A plan first {#plan}

The assistant first shows what changes and waits for your consent. You can do the same yourself:

```console
$ vpnhub plan "need youtube auto" "direct add example.com"
  need youtube auto
  direct add example.com
In 30 days 12 GB went through the VPN, with these rules it would be 4.0 GB:
  YouTube, 8.0 GB: through the VPN → direct
The VPN connects again, which takes some seconds
```

`vpnhub apply` with the same commands carries them out at once. When the VPN worked before and does not after that, everything goes
back by itself. `vpnhub undo` takes the last plan back, and what you have changed since then stays.

`vpnhub why` tells why a site goes the way it goes:

```console
$ vpnhub why example.com
example.com: direct. example.com is in the list of vpnhub direct
```

## Where a site opens {#compare}

Some sites do not serve people from another country, others know the addresses of some servers. Instead of trying the cities one by one:

```console
$ vpnhub compare example.com
example.com:
Way              Result
Without the VPN  opens, but stands still
Warsaw           opens, 210 ms
Amsterdam        opens, but does not let you in
```

The command changes nothing. To give the site a city of its own: `vpnhub ways add example.com --to warsaw`. One of the checks goes past
the VPN, so the provider sees the name of the site.

## What the assistant sees {#privacy}

The command `vpnhub snapshot` gives it everything in one answer: the state, the cities, your rules and settings, the traffic of services
and sites.

- **It has the names of sites that you have opened.** When the assistant works over the internet, its developer sees them. A model that
  runs on your computer sends them nowhere.
- There are no keys, passwords or addresses of the hub and the servers.
- You may leave the counting of traffic off, then the assistant learns nothing about the past. It still sees the sites that are open
  right now.

The assistant runs the same commands as you do, so VPN Hub cannot forbid it anything apart. It is the assistant that asks for your
permission: keep its confirmation of commands on if you want to see each of them.

All commands are described on the page [The app in a terminal](terminal.md). To an assistant that reads sites give the contents of
this documentation for AI: [llms.txt](https://alexeyshalaev.github.io/vpn-hub/llms.txt).
