// An event stream over a websocket, in EventSource's shape. A browser opens
// about six HTTP/1.1 connections to one address, over all its windows, and an
// EventSource keeps one for as long as it is open: with two of a tool's
// windows open every other request waited. Websockets are counted apart (255
// in Chrome, 200 in Firefox), so a stream over one takes none of the six.
//
// The server sends each event as one text frame, in the words of the event
// stream itself ("id: 7\ndata: {…}\n\n"; a frame with no data line, such as
// a heartbeat, is no event). It is built as an asset of its own too
// (assets/stream.js), for a tool's own pages: the kit's live() takes it as
// its EventSource.
//
// Unlike an EventSource it never connects again by itself: an end it didn't
// ask for is an error with readyState CLOSED, and its owner opens a new one.
import { socketScheme } from './socket.ts';

const field = (frame: string, name: string): string | undefined =>
  new RegExp(`^${name}: ?(.*)$`, 'm').exec(frame)?.[1];

export class SocketStream {
  onopen: ((ev: Event) => void) | null = null;
  onmessage: ((ev: MessageEvent) => void) | null = null;
  onerror: ((ev: Event) => void) | null = null;
  readyState = 0; // EventSource's: 0 connecting, 1 open, 2 closed
  private readonly ws: WebSocket;

  constructor(url: string) {
    const u = new URL(url, location.href);
    u.protocol = socketScheme(location.protocol);
    this.ws = new WebSocket(u.href);
    this.ws.onopen = (ev) => {
      this.readyState = 1;
      this.onopen?.(ev);
    };
    this.ws.onmessage = (ev) => {
      const data = field(ev.data as string, 'data');
      if (data === undefined) return;
      this.onmessage?.(new MessageEvent('message', { data, lastEventId: field(ev.data as string, 'id') ?? '' }));
    };
    this.ws.onclose = (ev) => {
      this.readyState = 2;
      this.onerror?.(ev);
    };
  }

  close(): void {
    this.readyState = 2;
    this.ws.onopen = this.ws.onmessage = this.ws.onclose = null;
    this.ws.close();
  }
}
