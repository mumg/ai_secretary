// This hook belongs to the plugin, not the host. It adapts the pinned draw.io
// API and applies layout as one native, undoable document change.
checkAllLoaded = function () {
  if (!mxScriptsLoaded || !mxWinLoaded) return;
  mxWinLoaded = false;
  App.main(function (ui) {
    window.addEventListener("message", function (event) {
      if (
        event.source !== window.parent ||
        event.data?.channel !== "secretary-drawio-inner"
      )
        return;
      const message = event.data;
      try {
        if (message.action === "read") {
          ui.editor.graph.stopEditing(false);
          const index = ui.pages?.indexOf(ui.currentPage) ?? 0;
          const bounds = ui.editor.graph.getGraphBounds(),
            scale = ui.editor.graph.view.scale;
          window.parent.postMessage(
            {
              channel: message.channel,
              id: message.id,
              xml: ui.getFileData(true),
              page: Math.max(0, index),
              bounds: {
                width: bounds.width / scale,
                height: bounds.height / scale,
              },
            },
            "*",
          );
        } else if (message.action === "apply") {
          const next = ui.getPagesForNode(
            mxUtils.parseXml(message.xml).documentElement,
          );
          const diff = ui.diffPages(ui.pages, next);
          ui.getCurrentFile().patch([diff], null, true);
          window.parent.postMessage(
            { channel: message.channel, id: message.id, ok: true },
            "*",
          );
        }
      } catch {
        window.parent.postMessage(
          {
            channel: message.channel,
            id: message.id,
            error: "Не удалось изменить диаграмму",
          },
          "*",
        );
      }
    });
  });
};
