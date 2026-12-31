// socket.ts
function socketScheme(protocol) {
  return protocol === "https:" ? "wss:" : "ws:";
}

// stream.ts
var field = (frame, name) => new RegExp(`^${name}: ?(.*)$`, "m").exec(frame)?.[1];
var SocketStream = class {
  onopen = null;
  onmessage = null;
  onerror = null;
  readyState = 0;
  // EventSource's: 0 connecting, 1 open, 2 closed
  ws;
  constructor(url) {
    const u = new URL(url, location.href);
    u.protocol = socketScheme(location.protocol);
    this.ws = new WebSocket(u.href);
    this.ws.onopen = (ev) => {
      this.readyState = 1;
      this.onopen?.(ev);
    };
    this.ws.onmessage = (ev) => {
      const data = field(ev.data, "data");
      if (data === void 0) return;
      this.onmessage?.(new MessageEvent("message", { data, lastEventId: field(ev.data, "id") ?? "" }));
    };
    this.ws.onclose = (ev) => {
      this.readyState = 2;
      this.onerror?.(ev);
    };
  }
  close() {
    this.readyState = 2;
    this.ws.onopen = this.ws.onmessage = this.ws.onclose = null;
    this.ws.close();
  }
};
export {
  SocketStream
};
