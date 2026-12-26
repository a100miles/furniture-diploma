// Run by experiment.py through playwright-cli. PORT, JOBS and OUT are filled in.
async page => {
  await page.setViewportSize({ width: 900, height: 640 });
  await page.goto("http://127.0.0.1:PORT/blank");
  await page.setContent(`IMPORTMAP<style>body{margin:0}#v{width:900px;height:640px}</style><div id="v"></div>`);
  // The same neutral room for all methods: only furniture and layout may differ.
  const look = { wall_hex: "#e9e5dd", floor_hex: "#c9b397", rug_hex: "#dddddd", curtain_hex: "#f0eee8", accent_hex: "#cccccc",
    rug: false, curtains: true, plant: false, floor_lamp: false, wall_art: false };
  for (const job of JOBS) {
    await page.evaluate(async ({ job, look }) => {
      const { RoomView } = await import("/scene.js");
      const saved = await (await fetch(`/api/run/${job.run}/0/${job.method}`)).json();
      globalThis.view ??= new RoomView(document.getElementById("v"), { select() {}, move() {} });
      view.renderer.setAnimationLoop(null);
      view.resize(); view.setRoom(saved.run.room, look);
      view.setNodes(saved.design.proposals[0].nodes, saved.design.products, look, true, null, new Set());
      view.view("orbit"); view.controls.update(); view.draw();
    }, { job, look });
    await page.screenshot({ path: `OUT/${job.name}.png`, timeout: 60000 });
  }
  return "rendered";
}
