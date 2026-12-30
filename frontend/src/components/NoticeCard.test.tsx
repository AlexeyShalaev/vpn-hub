import { renderToStaticMarkup } from "react-dom/server";
import { expect, it } from "vitest";
import { tFor } from "../lib/i18n";
import { useStore } from "../store";
import { NoticeForm, NoticeView } from "./NoticeCard";

const t = tFor(useStore.getInitialState().lang);
const notice = { id: "1", text: "Сегодня ночью <b>серверы</b> обновятся", at: 1_766_000_000, until: 1_766_090_000 };
const form = (now: typeof notice | null) =>
  renderToStaticMarkup(<NoticeForm notice={now} max={500} onSay={() => {}} onTakeBack={() => {}} />);

it("shows the text as a text", () => {
  const html = renderToStaticMarkup(<NoticeView notice={notice} />);
  expect(html).toContain("Сегодня ночью &lt;b&gt;серверы");
});

it("offers to take back only what is there", () => {
  expect(form(null)).not.toContain(t("notice.takeBack"));
  expect(form(null)).toContain(t("notice.say"));
  expect(form(notice)).toContain(t("notice.takeBack"));
  expect(form(notice)).toContain(t("notice.replace"));
});
