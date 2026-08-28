import { Application, Container, Graphics, Sprite, Text } from "pixi.js";
import type { Texture } from "pixi.js";

const WORLD = 4000;
const SEG_R = 9;

export type Snap = {
  me: { x: number; y: number; angle: number; mass: number; alive: boolean };
  snakes: {
    id: number; name: string; x: number; y: number; angle: number; mass: number;
    points: { x: number; y: number }[];
  }[];
  food: { x: number; y: number }[];
};

function tint(id: number): number {
  const h = (id * 137.508) % 360;
  const f = (n: number): number => {
    const k = (n + h / 30) % 12;
    return Math.round(255 * (0.55 - 0.45 * Math.max(-1, Math.min(k - 3, 9 - k, 1))));
  };
  return (f(0) << 16) | (f(8) << 8) | f(4);
}

export class Render {
  app = new Application();
  world = new Container();
  segTex!: Texture;
  foodTex!: Texture;
  snakes = new Map<number, { segs: Sprite[]; label: Text }>();
  foods: Sprite[] = [];
  camX = WORLD / 2;
  camY = WORLD / 2;

  async init() {
    await this.app.init({ resizeTo: window, background: 0x10131a });
    document.getElementById("app")!.appendChild(this.app.canvas);
    this.app.stage.addChild(this.world);
    this.world.addChild(new Graphics().rect(0, 0, WORLD, WORLD).stroke({ width: 6, color: 0x2a3040 }));
    this.segTex = this.app.renderer.generateTexture(new Graphics().circle(0, 0, SEG_R).fill({ color: 0xffffff }));
    this.foodTex = this.app.renderer.generateTexture(new Graphics().circle(0, 0, 4).fill({ color: 0xffffff }));
  }

  update(snap: Snap, prev: Snap | null, alpha: number, myId: number) {
    const seen = new Set<number>();
    for (const s of snap.snakes) {
      seen.add(s.id);
      let e = this.snakes.get(s.id);
      if (!e) {
        const label = new Text({ text: "", style: { fill: 0xccd3e0, fontSize: 13, fontFamily: "monospace" } });
        label.anchor.set(0.5);
        this.world.addChild(label);
        e = { segs: [], label };
        this.snakes.set(s.id, e);
      }
      const want = s.points.length + 1; // head + path
      while (e.segs.length < want) {
        const sp = new Sprite(this.segTex);
        sp.anchor.set(0.5);
        this.world.addChild(sp);
        e.segs.push(sp);
      }
      if (e.segs.length > want) {
        for (let i = want; i < e.segs.length; i++) e.segs[i].destroy();
        e.segs.length = want;
      }
      const c = s.id === myId ? 0xeef2ff : tint(s.id);
      const p = prev?.snakes.find((o) => o.id === s.id);
      const hx = p ? p.x + (s.x - p.x) * alpha : s.x;
      const hy = p ? p.y + (s.y - p.y) * alpha : s.y;
      e.segs[0].position.set(hx, hy);
      e.segs[0].scale.set(1.25);
      e.segs[0].tint = c;
      for (let i = 0; i < s.points.length; i++) {
        e.segs[i + 1].position.set(s.points[i].x, s.points[i].y);
        e.segs[i + 1].tint = c;
      }
      e.label.position.set(hx, hy - 26);
      e.label.text = `${s.name} (${Math.floor(s.mass)})`;
    }
    for (const [id, e] of this.snakes) {
      if (!seen.has(id)) {
        e.label.destroy();
        for (const sp of e.segs) sp.destroy();
        this.snakes.delete(id);
      }
    }
    for (let i = 0; i < snap.food.length; i++) {
      if (this.foods.length <= i) {
        const sp = new Sprite(this.foodTex);
        sp.anchor.set(0.5);
        this.world.addChild(sp);
        this.foods.push(sp);
      }
      const f = this.foods[i];
      f.visible = true;
      f.tint = tint(i * 7 + 1);
      f.position.set(snap.food[i].x, snap.food[i].y);
    }
    for (let i = snap.food.length; i < this.foods.length; i++) this.foods[i].visible = false;

    this.camX += (snap.me.x - this.camX) * 0.12;
    this.camY += (snap.me.y - this.camY) * 0.12;
    this.world.position.set(this.app.screen.width / 2 - this.camX, this.app.screen.height / 2 - this.camY);
  }
}
