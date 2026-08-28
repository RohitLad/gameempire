import protobuf from "protobufjs";
import protoSrc from "../../proto/game.proto?raw";

// wire message types — keep in sync with server/main.go and games/slither
export const MSG = { Join: 1, Input: 2, Welcome: 0x81, Snapshot: 0x82 } as const;

const root = protobuf.parse(protoSrc).root;
const types = {
  Join: root.lookupType("game.Join"),
  Input: root.lookupType("game.Input"),
  Welcome: root.lookupType("game.Welcome"),
  Snapshot: root.lookupType("game.Snapshot"),
};

export function frame(type: number, name: keyof typeof types, obj: object): Uint8Array {
  const t = types[name];
  const body = t.encode(t.fromObject(obj)).finish();
  const f = new Uint8Array(body.length + 1);
  f[0] = type;
  f.set(body, 1);
  return f;
}

export function decode(name: keyof typeof types, body: Uint8Array): any {
  return types[name].decode(body);
}
