// Custom elements start by themselves on every page, also when the theme changes pages without a reload.
{
  const english = document.documentElement.lang === "en";
  const tr = (ru, en) => (english ? en : ru);

  // The language button leads to the same page and place, and the choice is remembered like the theme.
  document.addEventListener(
    "click",
    (e) => {
      const link = e.target.closest?.(".md-select__link[hreflang]");
      if (!link) return;
      const page = location.pathname.slice(__md_scope.pathname.length).replace(/^en\//, "");
      link.href = new URL((link.hreflang === "en" ? "en/" : "") + page + location.hash, __md_scope);
      __md_set("lang", link.hreflang);
    },
    true,
  );

  const cities = [
    { name: tr("Амстердам", "Amsterdam"), land: tr("Нидерланды", "Netherlands"), ms: 48 },
    { name: tr("Хельсинки", "Helsinki"), land: tr("Финляндия", "Finland"), ms: 61 },
    { name: tr("Франкфурт", "Frankfurt"), land: tr("Германия", "Germany"), ms: 74 },
  ];

  /** The main screen of the app with made-up servers. */
  class VpnDemo extends HTMLElement {
    connectedCallback() {
      if (this.win) return;
      const at = (name) => this.querySelector(`[data-${name}]`);
      this.win = this.querySelector(".win");
      this.parts = Object.fromEntries(["title", "note", "you", "city", "name", "about", "net", "tag", "power", "cities"].map((n) => [n, at(n)]));
      this.broken = at("break");
      this.bank = this.querySelector("input[data-bank]");
      this.broken.checked = false; // a browser remembers it after a reload
      this.bank.checked = true;
      this.on = true;
      this.chosen = null; // null is "Automatic"
      this.now = cities[0];
      this.parts.power.onclick = () => {
        this.on = !this.on;
        this.look();
      };
      this.broken.onchange = () => this.look();
      this.bank.onchange = () => this.draw();
      this.parts.city.onclick = () => this.open(this.parts.cities.hidden);
      this.onkeydown = (e) => e.key === "Escape" && this.open(false);
      this.look(true);
    }

    disconnectedCallback() {
      clearTimeout(this.timer);
    }

    works(city) {
      return !(this.broken.checked && city === cities[0]);
    }

    /** Finds a city as the app does: the chosen one, or the first that answers. */
    look(atOnce) {
      clearTimeout(this.timer);
      const next = this.chosen ?? cities.find((c) => this.works(c));
      const lost = this.on && !this.works(this.now);
      if (!this.on) this.state = "off";
      else if (atOnce) this.state = "on";
      else {
        this.state = lost && this.now !== next ? "bad" : "wait";
        if (this.state === "wait") this.now = next;
        this.timer = setTimeout(
          () => {
            this.now = next;
            this.state = this.works(next) ? "on" : "bad";
            this.draw();
          },
          this.state === "bad" ? 1900 : 700,
        );
      }
      this.draw();
    }

    draw() {
      const { state, now, chosen, parts: part } = this;
      const moves = state === "bad" && now !== chosen;
      this.win.dataset.state = state;
      this.win.dataset.bank = this.bank.checked ? "yes" : "no";
      part.title.textContent = {
        on: tr("VPN включён", "VPN is on"),
        off: tr("VPN выключен", "VPN is off"),
        wait: tr("Подключаемся", "Connecting"),
        bad: tr("Нет связи", "No connection"),
      }[state];
      part.note.textContent = moves
        ? tr("Ищем другой город. В жизни это занимает до минуты", "Looking for another city. In real life it takes up to a minute")
        : state === "bad"
          ? tr("Выбран только этот город. С «Авто» приложение нашло бы другой", 'Only this city is chosen. With "Automatic" the app would find another')
          : "";
      part.name.textContent = state === "off" && !chosen ? tr("Авто", "Automatic") : now.name;
      part.about.textContent =
        state === "off"
          ? chosen
            ? now.land
            : tr("Первый, кто отвечает", "The first that answers")
          : state === "bad"
            ? tr("Не отвечает", "Does not answer")
            : [chosen ? "" : tr("Авто", "Automatic"), state === "on" ? `${now.ms} ${tr("мс", "ms")}` : ""].filter(Boolean).join(" · ") || now.land;
      part.net.textContent = {
          on: tr("Сайты видят адрес: ", "Sites see: ") + now.land,
          off: tr("Сайты видят ваш адрес", "Sites see your own address"),
        }[state] ?? tr("Ждём связи", "Waiting");
      part.tag.textContent = 
        state === "off"
          ? tr("Всё напрямую", "Everything direct")
          : this.bank.checked
            ? tr("Банки, госуслуги напрямую", "Direct: banks")
            : tr("Всё через VPN", "Everything through the VPN");
      part.power.textContent = state === "off" ? tr("Включить VPN", "Turn the VPN on") : tr("Выключить", "Turn off");
    }

    open(yes) {
      const { cities: list, city } = this.parts;
      const inside = list.contains(document.activeElement);
      list.hidden = !yes;
      city.setAttribute("aria-expanded", String(yes));
      if (!yes) {
        if (inside) city.focus();
        return;
      }
      list.replaceChildren(
        ...[null, ...cities].map((c) => {
          const row = document.createElement("button"), about = document.createElement("small");
          row.type = "button";
          row.setAttribute("aria-pressed", String(c === this.chosen));
          about.textContent = !c ? tr("Первый, кто отвечает", "The first that answers") : this.works(c) ? `${c.ms} ${tr("мс", "ms")}` : tr("не отвечает", "does not answer");
          if (c && !this.works(c)) about.className = "no";
          row.append(c?.name ?? tr("Авто", "Automatic"), about);
          row.onclick = () => {
            this.chosen = c;
            this.open(false);
            if (this.on) this.now = c ?? cities.find((x) => this.works(x));
            else this.now = c ?? this.now;
            this.look();
          };
          return row;
        }),
      );
      list.querySelector('[aria-pressed="true"]').focus({ preventScroll: true });
    }
  }

  const system = (() => {
    const { userAgent: ua, maxTouchPoints } = navigator;
    if (/iPhone|iPad/.test(ua) || (/Mac/.test(ua) && maxTouchPoints > 1)) return null; // no app yet
    return [["android", "Android", /Android/], ["windows", "Windows", /Windows/], ["mac", "macOS", /Mac/], ["linux", "Linux", /Linux/]].find((s) => s[2].test(ua));
  })();

  /** The button that knows the system of the visitor, and the same system in the list below. */
  class OsName extends HTMLElement {
    connectedCallback() {
      if (!system) return;
      this.textContent = tr("Скачать для ", "Download for ") + system[1];
      requestAnimationFrame(() => {
        const file = document.querySelector(`.files [data-os="${system[0]}"]`);
        file?.classList.add("mine");
      });
    }
  }

  class CopyLine extends HTMLElement {
    connectedCallback() {
      if (this.button || !navigator.clipboard) return;
      this.button = document.createElement("button");
      this.button.type = "button";
      this.button.textContent = tr("Копировать", "Copy");
      this.button.onclick = async () => {
        await navigator.clipboard.writeText(this.querySelector("code").textContent);
        this.button.textContent = tr("Готово", "Copied");
        setTimeout(() => (this.button.textContent = tr("Копировать", "Copy")), 1600);
      };
      this.append(this.button);
    }
  }

  /** The code on a screen opens the page /tv/#… or /move/#…, and the app takes what stands after #. */
  const appLink = (what, needed, without) =>
    class extends HTMLElement {
      connectedCallback() {
        const code = new URLSearchParams(location.hash.slice(1));
        if (!needed.every((part) => code.get(part))) {
          this.textContent = without;
          return;
        }
        const link = document.createElement("a");
        link.className = "md-button md-button--primary";
        link.href = `vpnhub://${what}?${code}`;
        link.textContent = tr("Открыть приложение", "Open the app");
        this.replaceChildren(link);
      }
    };
  const TvLink = appLink("tv", ["c", "k", "a"], tr(
    "Откройте VPN Hub на телевизоре и наведите камеру телефона на код: он приведёт сюда.",
    "Open VPN Hub on the TV and point the camera of the phone at the code: it leads here.",
  ));
  const MoveLink = appLink("move", ["k", "a"], tr(
    "Откройте в приложении «Настройки» → «Перенос и сброс» и наведите камеру телефона на код: он приведёт сюда.",
    "Open \"Settings\" → \"Moving and reset\" in the app and point the camera of the phone at the code: it leads here.",
  ));

  customElements.define("vpn-demo", VpnDemo);
  customElements.define("tv-link", TvLink);
  customElements.define("move-link", MoveLink);
  customElements.define("os-name", OsName);
  customElements.define("copy-line", CopyLine);
}
