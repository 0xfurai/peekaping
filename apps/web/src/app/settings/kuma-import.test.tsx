import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import type { KumaimporthttpReport } from "@/api/types.gen";
import { Dialog } from "@/components/ui/dialog";

vi.mock("@/hooks/useTranslation", () => ({
  useLocalizedTranslation: () => ({
    t: (key: string, vars?: { file?: string; number?: number }) => {
      const value = vars?.file ?? vars?.number;
      return value === undefined ? key : `${key}(${value})`;
    },
  }),
}));

import { KumaReport } from "./kuma-import";

const none = { tags: 0, proxies: 0, notificationChannels: 0, monitorGroups: 0, monitors: 0, maintenances: 0, statusPages: 0, incidents: 0 };

const render = (report: KumaimporthttpReport | null, importing = false) =>
  renderToStaticMarkup(
    <Dialog open>
      <KumaReport fileName="kuma.db" report={report} importing={importing} onClose={() => {}} onConfirm={() => {}} />
    </Dialog>
  );

const preview: KumaimporthttpReport = {
  preview: true,
  created: { ...none, monitorGroups: 1, monitors: 2 },
  records: {
    tags: [], proxies: [], notificationChannels: [], maintenances: [], statusPages: [], incidents: [],
    monitorGroups: [{ ref: "1", name: "Backend" }],
    monitors: [
      { name: "API", type: "http", active: true, groupRef: "1" },
      { name: "Cron", type: "push", active: false },
    ],
  },
  changes: [{ kind: "kuma_monitor_skipped_type", record: "monitor", name: "Game", reason: "steam" }],
};

describe("KumaReport", () => {
  it("names what a preview would add and what it leaves out, and offers the import", () => {
    const html = render(preview);
    expect(html).toContain("Backend / API (http)");
    expect(html).toContain("Cron (push, settings.workspace_import.kuma.paused)");
    expect(html).toContain("Game");
    expect(html).toContain("settings.workspace_import.confirm_button");
    expect(html).not.toContain("settings.workspace_import.result_title");
  });

  it("names the incidents, and counts the ones that become public", () => {
    const withIncidents = (open: boolean): KumaimporthttpReport => ({
      ...preview,
      created: { ...none, statusPages: 1, incidents: 2 },
      records: {
        ...preview.records!,
        statusPages: [{ title: "Status", slug: "status" }],
        incidents: [
          { title: "Slow checkout", page: "Status", public: open },
          { title: "Over", page: "Status", public: false },
        ],
      },
    });
    const html = render(withIncidents(true));
    expect(html).toContain("settings.workspace_import.created.incidents: 2");
    expect(html).toContain("Slow checkout (Status)");
    expect(html).toContain("settings.workspace_import.kuma.open_incidents(1)");
    expect(render(withIncidents(false))).not.toContain("open_incidents");
  });

  it("offers no import while there is no preview, for an empty one, and after the import", () => {
    expect(render(null)).toContain("kuma.reading(kuma.db)");
    for (const report of [null, { preview: true, created: none, changes: [] }, { ...preview, preview: false, records: undefined }]) {
      expect(render(report)).not.toContain("settings.workspace_import.confirm_button");
    }
    expect(render({ ...preview, preview: false, records: undefined })).toContain("settings.workspace_import.result_title");
  });

  it("offers the import of a database that only replaces settings", () => {
    const html = render({ preview: true, created: none, changes: [{ kind: "retention_replaced", record: "settings", from: "180", to: "90" }] });
    expect(html).toContain("settings.workspace_import.confirm_button");
    expect(html).not.toContain("settings.workspace_import.kuma.nothing");
  });

  it("shows why an import failed beside the preview, to try again", () => {
    const html = renderToStaticMarkup(
      <Dialog open>
        <KumaReport
          fileName="kuma.db"
          report={preview}
          importing={false}
          failure={{ message: "The server is reading another file", problems: ["monitor 1: url is required"] }}
          onClose={() => {}}
          onConfirm={() => {}}
        />
      </Dialog>
    );
    expect(html).toContain("The server is reading another file");
    expect(html).toContain("monitor 1: url is required");
    expect(html).toContain("settings.workspace_import.confirm_button");
  });

  it("can't be left while it imports", () => {
    expect(render(preview, true).match(/disabled=""/g)).toHaveLength(2);
  });
});
