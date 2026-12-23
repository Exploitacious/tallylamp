import { describe, expect, it } from 'vitest';
import { decode, parse } from './subfile';

describe('a subtitle file from this screen', () => {
  it('is read whether it is srt or vtt, with any line ends', () => {
    const srt =
      '1\r\n00:00:01,500 --> 00:00:03,000\r\nHello.\r\n<i>Who</i> is <font color="red">there</font>?\r\n\r\n2\r\n00:01:02,000 --> 00:01:04,250\r\n{\\an8}A sign\r\n';
    expect(parse(srt)).toEqual([
      { from: 1.5, to: 3, text: 'Hello.\n<i>Who</i> is there?' },
      { from: 62, to: 64.25, text: 'A sign' },
    ]);
    const vtt =
      'WEBVTT\n\nNOTE made by hand\n\nintro\n01:02.000 --> 01:04.250 line:0\nA sign\n\n00:01.5 --> 00:03.000\nHello.';
    expect(parse(vtt).map((s) => [s.from, s.text])).toEqual([
      [1.5, 'Hello.'],
      [62, 'A sign'],
    ]);
  });
  it('leaves out what has no time, no words or ends before it begins', () => {
    expect(parse('just a letter\n\nto somebody')).toEqual([]);
    expect(parse('1\n00:00:03,000 --> 00:00:01,000\nBackwards\n\n2\n00:00:04,000 --> 00:00:05,000\n\n')).toEqual([]);
  });
  it('knows files from before UTF-8', () => {
    expect(decode(new Uint8Array([0x63, 0x61, 0x66, 0xe9]).buffer)).toBe('café');
    expect(decode(new TextEncoder().encode('café').buffer as ArrayBuffer)).toBe('café');
    expect(decode(new Uint8Array([0xff, 0xfe, 0x61, 0x00]).buffer)).toBe('a');
  });
});
