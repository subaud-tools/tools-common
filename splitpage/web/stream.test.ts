// The event stream over a websocket, with a stand-in socket.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { SocketStream } from './stream.ts';

class Socket {
  static last: Socket;
  onopen: ((ev: Event) => void) | null = null;
  onmessage: ((ev: { data: string }) => void) | null = null;
  onclose: ((ev: Event) => void) | null = null;
  closed = false;
  readonly url: string;
  constructor(url: string) {
    this.url = url;
    Socket.last = this;
  }
  close(): void {
    this.closed = true;
  }
}
Object.assign(globalThis, { WebSocket: Socket, location: new URL('https://cast.ws.example.test/term?session=a') });

test('a frame is an event with its id and data, and a heartbeat is none', () => {
  const s = new SocketStream('/api/x?session=a%2Fb');
  assert.equal(Socket.last.url, 'wss://cast.ws.example.test/api/x?session=a%2Fb');
  const got: string[][] = [];
  s.onmessage = (ev) => got.push([ev.lastEventId, ev.data as string]);
  Socket.last.onopen!(new Event('open'));
  assert.equal(s.readyState, 1);
  for (const data of [': ok\n\n', 'id: b-7\ndata: {"type":"home","data":"id: 9"}\n\n', ': hb\n\n', 'data: {}\n\n']) Socket.last.onmessage!({ data });
  assert.deepEqual(got, [['b-7', '{"type":"home","data":"id: 9"}'], ['', '{}']]);
});

test('an end nobody asked for is an error, closed; close says nothing', () => {
  const s = new SocketStream('/api/x');
  let errors = 0;
  s.onerror = () => errors++;
  Socket.last.onclose!(new Event('close'));
  assert.deepEqual([s.readyState, errors], [2, 1]);
  const t = new SocketStream('/api/x');
  t.close();
  assert.deepEqual([t.readyState, Socket.last.closed, Socket.last.onclose], [2, true, null]);
});
