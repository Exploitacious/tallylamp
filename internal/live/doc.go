// Package live brings a live channel into the house once, writes it to disk as it
// arrives, and plays it from there to any number of screens. What is on disk is
// the reel: it can be paused, rewound, returned to later and kept.
//
// # From the line to the disk
//
// An ingest owns one grant and one upstream connection. It reads the transport
// stream (internal/media/ts), cuts it at key pictures (cutter) and appends each
// segment to the shelf of its channel, a directory of numbered files with an index.
// Packets are copied, not rewritten, and everything a program has comes along: the picture whatever it
// is (1080i, MPEG-2, 10 bits), every sound track, subtitles sent as pictures, teletext, and what the
// tables say about them. The index says what is in each segment (inside). Only a stream without a place to cut, or in
// a format we do not take apart, goes through ffmpeg on the way (feed, converter), as H.264 with its main sound.
//
// One of the sound tracks is the main one (ts.Stream.better): the first in the station's language, in 5.1
// if there is one. It decides where a segment ends, it is the first in our tables, and it is what a player gets
// that takes one track. It also stands in for another one that somebody chose and that the station does not send for a while
// (piece.lacks, Reader.chosen). A player that has begun would need a key picture to take another PID or another format, and
// there may be none for six seconds. So the main sound is made into the format of that track and goes out under its PID, from
// the first segment on that lacks it, and the player notices nothing. Where they take turns a tenth of a second may be missing.
//
// # From the disk to a screen
//
// Two kinds of screens read the same files. One that says it takes the transport stream (copies.Screen.TS, a TV
// with a player of its own) is sent the files as they are and picks among the tracks by itself. A browser is sent the
// picture and the main sound. What a screen of either kind cannot play is made for it (ways.go). There is one set of
// segments, and beside each what somebody has asked for:
//
//   - A voice: its main sound as AAC with six channels or with two, made once for everybody who needs that many
//     (sound.go), or in the format of the track it stands in for. While a channel is on, one ffmpeg for each voice of
//     the first kind in use makes it as the sound comes in (tap.go), so changing the channel does not wait for a
//     program to start. Behind the edge, in recordings, and wherever that ffmpeg has nothing, a segment's voice is made
//     from the disk. Both lie on one grid of frames and join without a seam.
//   - A picture: smaller for a slow connection, or progressive H.264 without HDR for a screen that cannot show
//     what came (small.go). Fields become pictures at their own rate, 50 or 60 a second. When the machine is slow, it
//     is made in a hurry, which costs some of its sharpness; when it is too slow even for that, the picture gets
//     smaller, then has half as many frames, and then the screen is told in a sentence.
//
// A segment that needs nothing goes out as the file it is, also to a browser when there is nothing beside the
// picture and the main sound. Any other is put together as it is sent
// (build.go): as a transport stream, or in fragments of MP4 when it holds HEVC, which Apple takes from
// nothing else, or E-AC-3, which hls.js takes from nothing else. Fragments also name the colors.
//
// Which way it goes is decided for the first segment a screen gets. The number of channels may change after
// that, as at every commercial break of an American station. A voice keeps the number it has: it has six
// from the moment a channel has once had more than two. AAC that plays as it is cannot, so there the
// playlist has a break, and the one segment with both is made anew with the channels of its beginning. In
// Chrome the sound was away for 20 to 30 ms.
//
// A picture is made of one segment at a time, by an ffmpeg of its own, with the last group of pictures before
// it as a run-up: what refers to that decodes, and the first field is woven with the one before it. So the
// pictures of all segments together are those of the channel, each once and at its time, in whatever order they
// are made. Captions come along in the picture. A piece that begins without a key picture needs the pieces
// back to one. That a screen could not decode what it was sent (copies.Ask.Safe) is its own affair: it has the picture
// and the sound converted, whatever they are, because it cannot tell which of them failed. The others do not.
//
// It costs time to make a segment, about half of what it plays on a busy machine from 2014. So a channel that most
// browsers cannot show is cut into segments half as long, the first answer waits for a second of picture, and what comes
// next is made ahead (ahead). Pictures are kept for an hour, so going back in what one has watched waits for nothing.
//
// Only so many conversions run at once (places.go), and the others stand in line. What somebody waits for goes first, and
// of that first what is for the screen that has the least left to play. Work is given up when nobody waits for
// it and no screen that needs it is near: what one screen does, going somewhere else or away, never costs another one, or
// a recording, what it waits for.
//
// When an ingest ends, whether revoked, abandoned or given up, the connection is
// closed first, the grant is released next, and only then are the last files
// finished. A reader of an ended ingest gets a finished playlist, so its screen
// plays what is left and stops by itself.
//
// # What "now" means
//
// A provider has some seconds of a channel ready for whoever connects: about 15 s
// of it arrive in the first 4 s, then it sends in real time. So the first picture
// that arrives is not from now, and calling it that would soon put the edge of the
// channel 11 s into the future. The rule is:
//
//   - The first picture after a break was on air 15 s before it arrived, or right
//     after what the shelf already has, whichever is later.
//   - From there on only media time counts. A picture has one moment, whatever the
//     network does, so "back to 7:12" and a recording from 7:00 to 7:30 mean the same
//     pictures for everyone, now and after a restart.
//   - If the edge would still be ahead of the clock, following segments are dated up
//     to a twentieth of their length early until it is not. Time on a channel never
//     runs backwards by more than that.
//
// Broadcasts reach a provider with a delay of their own, usually longer than all of
// this, so nobody can tell these seconds from the real thing. What people would
// notice is a program that starts before its time, and that cannot happen.
//
// # Where a player starts
//
// The playlist says so in EXT-X-START: two target durations from the edge, or at
// the beginning of this ingest if that is nearer. The second half matters. The
// window may reach back to a stretch from an hour ago, and a player left to its
// habit of starting three segments from the end would start in that. A fresh
// channel therefore starts on its first picture and has the rest of the burst
// as its buffer, about 11 s, which stays for as long as it plays.
//
// The first playlist request waits for the first segment. That is one second of
// media even when key pictures are ten seconds apart (see cutter), so with a burst
// the segment is there about a third of a second after the first byte. In Chrome
// with hls.js the first picture followed the first byte by 450 to 550 ms, and joining a
// channel that was on took 110 to 230 ms.
//
// For a TV half a second is enough, and it is there after a fifth. Then the second piece has no key picture, and
// hls.js cannot begin with such a piece: it asks for the one before it, again and again. So with a browser waiting for a
// picture that it gets as it comes, that happens only when a second goes by without a key picture; and a browser that
// comes later has those pieces made anew, with one (Reader.way). The next ones are one and then two seconds long,
// because a player has to have something in hand before it can wait for a long one.
//
// For hls.js 1.7:
//
//   - Leave lowLatencyMode on. It makes the player ask for the next segment before
//     it exists (_HLS_msn) and the server answer when it does.
//   - Set backBufferLength to about 60. The default keeps everything played in memory.
//   - Leave liveMaxLatencyDuration alone. Anything finite pulls a viewer who rewound
//     back to the edge.
//   - Give manifestLoadPolicy a maxLoadTimeMs above 30 s, or it gives up on a slow
//     channel before we do.
//   - To go back to live, seek to the end of the last playlist minus Behind.
//
// # Long windows
//
// A two hour window is 1,800 segments and 47 KB of playlist. hls.js reads that once
// and then asks for changes only (_HLS_skip), which are about 500 bytes. With 2,260
// segments listed, a seek to any part of the window took 90 to 120 ms in Chrome,
// 310 to 430 ms with the processor slowed six times, and the page held 57 MB. The
// player keeps the whole list in memory but only the media around the playhead.
//
// Safari plays the same playlist itself. It does not ask for delta updates, reads
// the full list every target duration (6 s), and shows all of it as seekable;
// compress playlists on the way out and that is 1 KB/s. EXT-X-START and
// EXT-X-PROGRAM-DATE-TIME are honored by it, getStartDate gives the wall clock.
// This paragraph is from Apple's documentation, not from a device: check it on one.
// Chrome's own player was tried: it plays these playlists, breaks included, but
// refuses to start on a single segment, which is what Native is for, and offers no
// seekable range. Prefer hls.js wherever it runs.
//
// The target duration is 6 s unless key pictures are further apart than that; then
// it is the longest segment listed, and it never goes down for one reader. Segment
// and break numbers are part of the index, so they survive restarts, evictions and
// a channel being left and come back to.
//
// # Streams that cannot be entered
//
// H.264 with open groups of pictures often orders the decoder, just after a key
// picture, to forget pictures from before it. Whoever starts at that key picture
// does not have those. Chrome's decoder then fails for good: the channel plays, and
// breaks the moment somebody rewinds or joins. The reader notices such orders
// (ts.VideoInfo.LooksBack) within the first pictures and says so of every segment, and browsers
// get the picture encoded again. A TV is sent it as it came.
//
// # What never happens
//
//   - A second connection, for probing or anything else.
//   - A request that waits without end: the first playlist 45 s at the very most, the
//     next one 8 s, a converted segment 9 s, in line or being made (ErrBehind). A screen that is stopped
//     while its request waits gets the end of the list, not an error.
//   - More programs at once than the machine can run, however much is asked for.
//   - Memory that fills because a sender is broken. What waits for its picture, a piece being put together, a
//     packet that does not end, the tables: each has a bound far above what a station sends (waiting.add,
//     cutter.guard, ts.Demuxer). What is left out is counted and said in the log (feed.confess).
//   - A file name made from provider text. Channel keys are reduced and hashed;
//     segment names are parsed as numbers and looked up.
//   - An ffmpeg that outlives us. See process.
//
// Not handled: a browser cannot choose another sound track and is only told which there are, and subtitles that
// come as pictures or teletext are for players that read them from the stream. A channel that has to be converted
// before it is cut loses its other tracks. Of two pictures in one program the first is kept.
package live
