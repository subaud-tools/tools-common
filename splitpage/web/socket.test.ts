import assert from 'node:assert/strict';
import { test } from 'node:test';
import { frameSignIn, goesBySelf, signInAddress, signInHeader, socketScheme, type TypedBox, typedBox } from './socket.ts';

test('an https page opens its terminal socket over wss', () => {
  assert.equal(socketScheme('https:'), 'wss:');
});

test('an http page opens its terminal socket over ws', () => {
  assert.equal(socketScheme('http:'), 'ws:');
});

const home = 'https://billet.subaud.io/?w=tools';
const page = 'https://cast.tools.billet.subaud.io/split?session=s1&t=secret#x';

test('billet’s header on an answer marks the sign-in ended; any other answer does not', () => {
  assert.equal(signInHeader(new Headers({ 'X-Billet-Signin': home })), home);
  assert.equal(signInHeader(new Headers()), null);
  assert.equal(signInHeader(new Headers({ 'X-Billet-Signin': 'javascript:alert(1)' })), null);
  assert.equal(signInHeader(new Headers({ 'X-Billet-Signin': 'not an address' })), null);
});

test('Sign in goes to billet’s start page with then=open and to= the split page, without its token', () => {
  const to = new URL(signInAddress(home, page));
  assert.equal(to.origin + to.pathname, 'https://billet.subaud.io/');
  assert.equal(to.searchParams.get('w'), 'tools');
  assert.equal(to.searchParams.get('then'), 'open');
  assert.equal(to.searchParams.get('to'), 'https://cast.tools.billet.subaud.io/split?session=s1#x');
  const bare = new URL(signInAddress('https://billet.subaud.io/', page));
  assert.equal(bare.searchParams.get('w'), null);
  assert.equal(bare.searchParams.get('then'), 'open');
});

test('a frame’s kit.signin counts only with an http(s) address on the place’s https home', () => {
  assert.equal(frameSignIn({ type: 'kit.signin', to: home }, home), home);
  assert.equal(frameSignIn({ type: 'kit.signin', to: 'https://evil.example/' }, home), null);
  assert.equal(frameSignIn({ type: 'kit.signin', to: 'javascript:alert(1)' }, home), null);
  assert.equal(frameSignIn({ type: 'kit.shown', to: home }, home), null);
  assert.equal(frameSignIn('kit.signin', home), null);
});

test('with no billet home (a local split page) every kit.signin is ignored', () => {
  assert.equal(frameSignIn({ type: 'kit.signin', to: home }, '/'), null);
  assert.equal(frameSignIn({ type: 'kit.signin', to: home }, ''), null);
  assert.equal(frameSignIn({ type: 'kit.signin', to: 'http://billet.subaud.io/?w=tools' }, 'http://billet.subaud.io/?w=tools'), null);
});

test('the split page goes to sign-in by itself only as the whole tab, with no tool tab open and nothing typed on it', () => {
  assert.equal(goesBySelf({ whole: true, tabs: 0, typed: false }), true);
  assert.equal(goesBySelf({ whole: true, tabs: 1, typed: false }), false, 'a tool frame may hold a note it can’t read');
  assert.equal(goesBySelf({ whole: true, tabs: 0, typed: true }), false);
  assert.equal(goesBySelf({ whole: false, tabs: 0, typed: false }), false);
});

test('a box holds typed text when its value differs from what it was drawn with', () => {
  const box = (o: Partial<TypedBox>): TypedBox => ({ localName: 'textarea', type: '', value: '', defaultValue: '', readOnly: false, disabled: false, ...o });
  assert.equal(typedBox(box({})), false);
  assert.equal(typedBox(box({ value: 'a note' })), true);
  assert.equal(typedBox(box({ localName: 'input', type: 'text', value: 'q', defaultValue: 'q' })), false);
  assert.equal(typedBox(box({ localName: 'input', type: 'search', value: 'q2', defaultValue: 'q' })), true);
  assert.equal(typedBox(box({ localName: 'input', type: 'checkbox', value: 'on', defaultValue: '' })), false);
  assert.equal(typedBox(box({ value: 'x', readOnly: true })), false);
  assert.equal(typedBox(box({ value: 'x', disabled: true })), false);
});
