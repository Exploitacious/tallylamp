# Changelog

All notable changes. Format: [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

- Fixed in the web app in TV mode: opening a movie or show from a list puts the ring on Play. It could land on "Mark as watched" or another button, depending on where the poster stood.
- TV: the Duration of a recording at a set time shows each unit under its number and says "1 hour", where "minutes" was cut off and one hour read "1 hours".
- TV: what a switch does is read to its end in a sheet. The explanation of "Give this device priority" was cut in the middle of its last word.
- Web: while "Back to" a channel or a skip is offered, a second video in the lower right stands in the upper right, so the offer no longer lies on its buttons.
- "Record" in the player says that the End late minutes come on top of the program's end, in the web app and on the TV, so the time it offers no longer differs from the time it confirms.
- Fixed in the web app: "Back to" a channel is offered only right after changing from one channel to another, not over a movie or an episode, and not after Stop.
- In the TV app, what is being recorded is named by its booking on Home, in the menu and under Recordings, with the time the recording ends, its extra minutes included. A recording of a part says of which program.
- Fixed in the TV app: behind a question about another movie or channel, the picture of what was on is covered.
- Fixed in the web app: a channel's page no longer breaks when two recordings of the same name run on it until the same time.
- Fixed: when a program was recorded under the same number and for the same hours in a database that was lost and again in the one made anew, the second recording could not be put aside for an import, and its number could not record again. Both are kept now, and each comes back with the file that has it.
- Fixed in the web app: while something is recorded, the search field in the bar of a desktop window says "Search" where its whole hint has no room, instead of ending in dots.
- Fixed in the web app: when saving a clip, a program that has just begun no longer sticks out of the strip.
- Fixed: what is being recorded is named by its booking everywhere (the lamp, Home, Activity, the channel page, the guide, the player), and says when it ends, its extra minutes included. `Recording` has `until` and `part`, and `Line` has `recording`.
- Fixed: a booking that keeps only a part of a program no longer reads as if the whole show was being recorded. It says that it records a part.
- Fixed: a recording that ended early (stopped and kept, or broken off) no longer says more is left than there is. Everybody's place in it takes its real length, and what is past the end by then counts as watched. Places kept before this are put right when the server starts.
- Fixed in the web app: a recording nobody named has its hour over its menu, shows the watched mark, and says its channel once in Activity and while it runs. A weekly one says its hour once among the series.
- Fixed in the web app: a weekly recording by time is ended by "Stop recording this time slot" in every menu, not "this series" in one of them.
- Fixed in the web app: recordings that wait say their day, so two at the same hour can be told apart.
- Fixed in the web app: a late word about a change of a recording no longer follows its cancellation.
- Fixed in the web app: a clock time in the middle of a sentence has its "at" ("Recording tomorrow at 8:00 PM").
- Fixed: a child who picks another movie from "Versions" is told that an adult can play it. Nothing is kept as picked, one picked earlier does not count for a child, and no "Try again" is offered.
- Fixed in the web app in TV mode: the small picture moves out of the way of what you are on, so it no longer hides a title or its time.
- Fixed in the web app in TV mode: "Return to player" and "Stop" are in Activity also when nothing uses your provider's connection, and the player's "More" has "Stop".
- Fixed in the web app in TV mode: "Remote buttons" says what your remote's keys do, before any keyboard key.
- Fixed in the web app in TV mode: arrows read to the end of a sheet or page that ends in words.
- Fixed in the web app: the question before "Stop stream" closes, and says so, once another stream has the connection, also when its words stay the same, as after that device changed channels.
- Fixed in the web app: a message with "Undo" no longer lies on the buttons of an open sheet or menu. It stands beside or above it, or at the top of the window where there is no room, and the sheet does not move. With large text on a small phone it is read from its first words, which could stand above the window or be scrolled past.
- Fixed in the web app: closing a question without an answer, such as "This may be another movie", who has the connection or the PIN pad, leaves everything as it was. What was paused stays paused at its speed, in the corner or in full, you are back on the page you asked from, and nothing of the other picture shows behind the question. A second video made full screen stays until the main picture has it.
- Fixed in the web app: after "Select all", pressing a checked channel takes that one out, where it used to keep that one alone. The number and what you do next are all but these, also for channels you have not scrolled to. `POST /api/channels/edit` takes `except` beside `where`, and with `try` says how many of them the list has (`excepted`).
- Fixed in the web app: with large text on a small phone, choosing channels in Settings no longer puts the buttons for them over the whole screen, so the list stays in sight.
- Fixed in the TV app: closing a question such as "This may be another movie", or leaving the PIN pad, leads back to the page you pressed on, with what was playing in its corner as it was. It used to stay on the whole screen. A movie that is refused does the same and says why.
- In the TV app a question with a single answer, such as "Play it anyway", has "Cancel" beside it.
- Fixed in the TV app: where only an adult can play a movie, a child gets "Close" and no "Try again" that brings the same answer.
- Fixed in the TV app: a screen reader calls a weekly recording by time "Part of a weekly schedule", not "Part of a series".
- Fixed in the web app: "Clear watchlist" takes exactly what its line counted, so what was saved since, on this screen or another, stays. Its Undo brings back that removal and no other. `POST /api/watchlist/remove` takes named titles, saved programs and reminders in one step, so an app can remove a saved program and keep the reminder of the same broadcast.
- Fixed: "Default" for start early and end late means the household's minutes also when a recording or a series is changed. `padStart` and `padStop` of -1 say so, and 0 is none.
- Fixed: a question about a movie or the provider, such as "This may be another movie", no longer shows the picture and name of what somebody else is watching or recording at that moment. Nothing about it is sent with the question, which stays as it is when somebody else starts, stops or changes channels.
- A recording by time that nobody names is called after its channel ("Marigold"), a weekly one too, without an hour that goes wrong when the times are changed. Every place shows its hours beside it, and the server's sentences add them ("Marigold at 6:15 PM will be recorded."). Names given before stay. Its rows and a schedule's sentence say the channel once.
- Fixed: a recording by time, such as a weekly one, no longer moves a recording of the same name that you booked for other hours that evening. Both are recorded.
- Changes to many channels at once, such as listing times, locks, hidden channels and groups, have "Undo" in the web app, and so does resetting one channel. Each channel gets back what it had, and one that was changed again since stays as it is (`?undo=1`, `POST /api/channels/undo/{id}`).
- Fixed in the web app: the long names of your provider's groups are whole in the guide's list, where two that differ only in their last word looked the same.
- Fixed in the web app: the guide goes all the way to the hour you ask for. From a search such as "Guide at 8 PM", "Tonight" or another day it could stop at once, or halfway, when its listings arrived while it was moving.
- Fixed: Stop pressed in the very moment a picture starts left it running on the server for half a minute, with your provider's connection taken. It ends at once now, in the web app and on the TV. `POST /api/play` and `/seek` take a name for the request (`ask`), and `DELETE /api/play/{ask}` ends what was opened for it.
- Fixed in the TV app: when a movie or show is on TV, its page says the day and the hour whole, "Wednesday 6:00 PM" and not "Wednesday 6:0...".
- Fixed in the TV app: a child's profile is no longer offered "Schedule a recording", "Other airings" or changes to a recording, which only an adult can do. The Recordings page says so.
- Fixed in the TV app: under "Locked channels and groups" nothing says "Unlocked" before the PIN is entered.
- Fixed in the TV app: "Other airings" and "Add a picture" can be closed while they load, and after they could not.
- Fixed in the TV app: a program's details over the guide dim the page behind them and have an edge, and messages stay clear of them.
- Fixed in the web app: a menu that stayed open did more, or other, than it offered. "Delete 1 watched episode" could delete two, ending a rule or deleting a list took what another device had changed meanwhile, and a record line of the player could record the next program. A menu now does what it said when you opened it: to those things, in that version. What has changed is kept and you are told, or the menu closes and says why. The question before "Stop stream" keeps its words and stops whom it named or nobody, and once it would stop more than it named it closes and says so. The question of who gets the connection is asked again then.
- Fixed in the web app: the channels of a list, in Favorites and in the guide, follow a change made on another device without a press, and the number beside the list counts the rows that are there.
- Fixed in the web app: "Select multiple" in Favorites counts and acts on only the channels still on screen, and ends when another list takes the place of the one you chose on, so "Remove" no longer takes them out of Favorites instead.
- Fixed: deleting or canceling a recording, series, channel list or household group just after you changed it yourself (priority, protection, name, channels) could be refused as "changed meanwhile". Your own change no longer stands in the way, also when you reload while both are on their way. Somebody else's change still does.
- Fixed in the web app: a new length for a weekly recording is saved and shown in its preview.
- Fixed in the web app: days added to a series that is recorded by keywords are saved as "Day or keyword", as the sheet promises, and no longer ask for both.
- Fixed in the web app: pressing a household group on a channel no longer takes the channel out of the other groups.
- Fixed in the web app: a new channel name is saved also when the channel has no number, or you emptied the number.
- Fixed in the web app: two quick presses on a channel's "Listing times" move them two steps, not one.
- Fixed in the web app: "Schedule a recording" keeps the day you chose when midnight passes while it is open.
- Fixed in the web app: a name, number or username that you type and type back is left alone, also when another device changes it, so Online services no longer signs out a login added meanwhile.
- Fixed in the web app: the preview of provider group names compares with the names you see now, so turning the cleanup off no longer says that nothing will change. It shows that it is loading, and when it can't, why.
- Fixed in the web app: while a series is checked after a change, the sentence and times of the old choice no longer stand beside the new one.
- Fixed in the web app: the subtitles of one episode no longer show up in the sheet of the next when your server is slow.
- Fixed in the web app: the language of a subtitle file you add starts at "Automatic"; the list no longer shows a language that was not sent.
- Fixed in the web app: a form writes only what you changed in it, so it no longer puts back what was changed on another device.
- Fixed in the web app: saving one form leaves what you typed in another one on the same page.
- Fixed in the web app: "Test and save" saves exactly what it tested, also when a field changes during the test.
- Fixed in the web app: a sheet or part of a page that needs your server shows that it is loading, and when it can't, why, with "Try again".
- Fixed in the web app: when you move quickly to later hours of the guide, the bar below names the program and offers "Remind me" as soon as its listing arrives. It could stay with the channel's name.
- In the TV app the light fill marks only what OK presses now: a main button without the ring looks like any other button, and what is switched on or chosen (private watching, statistics, a filter) has a check.
- Fixed in the TV app: words over the picture can be read on a white one at every menu transparency. Under the words and around the selection there is as much dark as they need; between and beside the lines the picture still shows. The day a channel's schedule shows has a line under its name.
- Fixed in the TV app: a sentence, the sleep timer's last minute, a reminder and "Paused" no longer lie on captions, which move out of their way.
- The TV app no longer says in a sentence what the screen already shows, such as the time left on the sleep timer's button or a switch you just turned.
- Fixed in the TV app: the menu at the side dims every page alike.
- Fixed in the TV app: a small picture in the corner is no longer seen through a menu that lies over it.
- Fixed in the TV app: on Android 16 the remote's Back button works everywhere again, such as from the full screen to the guide.
- Fixed in the TV app: with the picture in the box's own corner (after Home), a reminder always stands over the app in front. On a busy box it could end up inside the small picture.
- Fixed in the TV app: a long menu comes to rest on a whole line.
- Fixed in the TV app: leaving Multiview with Back keeps every picture that was there, not two of them, and "Same as last time" names them all, a line each, also with large text. The one that was heard and the large one are so again.
- Fixed in the TV app: the last Multiview is kept for each profile, and checked before it is named: what is locked, gone or not for you is left out. A set that was kept for the whole TV is dropped.
- Fixed in the TV app: a sentence on the Multiview page stands at the top and no longer lies on the buttons, such as the names under "Same as last time".
- Fixed in the TV app: words typed into Search, or a name that was pressed to search for it, are not there for the next profile. Back no longer leads them through the pages that were opened before them, and reminders of the last profile are not shown to the next one, also when the server does not answer at that moment.
- Fixed in the TV app: with "Default player" set to another app and no such app installed, Settings says that videos play on this TV, also after an app is installed or removed.
- Fixed in the TV app: a menu, a sheet or a question does only what its words said when it was opened. What another device has changed meanwhile is left as it is and you are told so: a channel group, a series rule, ticked recordings, a program guide, a booking that has begun since, or an episode you marked as unwatched. "Clear" on the watchlist takes what was counted and leaves what was added since. A favorite star goes the way the line said.
- Fixed in the TV app: a deletion or a cancel pressed while your own change to the same thing is still on its way waits for it, instead of saying that it was changed meanwhile.
- Fixed in the TV app: Hidden channels and groups and Locked channels and groups follow what another device changes while they are open, and say so, with "Try again", when they could not be read anew.
- Fixed in the TV app: "Save" on a recording, a series or a setting that you left as it was writes nothing, and with something changed only that is sent. What another device set meanwhile, such as how long a series keeps episodes, a new end time, a profile's name, a PIN rule or a household default, is no longer put back.
- Fixed in the TV app: editing a series that is recorded by the clock no longer resets how long its episodes are kept.
- Fixed in the TV app: "Change listing times" for a group or several channels no longer resets them all when you press OK on an untouched dial that says "No change"; "Use original" does that.
- Fixed in the TV app: a form with something typed or changed in it is still there when you come back after the screen saver or another app, however long that was.
- Fixed in the TV app: watchlist, recordings, program guide sources, lists, followed teams, household settings, devices, older history and more say that they are loading or why they could not be read, and offer "Try again", instead of standing empty or claiming that there is nothing.
- Fixed in the TV app: unlocking a channel, "Undo" after a change to channels or groups, removing a program guide and "Show or hide channels" no longer go on with half an answer, or none, when your server does not reply. They say so and leave things as they are.
- Fixed in the TV app: an episode of a series that is no longer recorded, or whose rule could not be read, no longer offers "Stop recording this series", which did nothing.
- Fixed in the TV app: the sentence under a series rule goes as soon as you choose something else, instead of describing the choice before.
- Fixed in the TV app: where the guide's groups did not load, their column says why and offers "Try again", instead of staying empty.
- Fixed in the TV app: "Select multiple" on the Watchlist tells a saved program from the reminder of the same broadcast, so removing one keeps the other. One message says how many went, and its "Undo" brings back exactly those.
- Fixed in the TV app: "Clear watchlist" takes exactly what its line counted, so what was saved since, on this screen or another, stays. The message says how many went when some were already gone.
- In the TV app "Remove" and the number of ticked things stay on the screen while you move among the cards of the Watchlist.
- Fixed in the TV app: "Default" for start early and end late means the household's minutes also when a recording is changed. A series rule shows those minutes beside "Default" too.
- In the TV app a recording by time that nobody names is called after its channel. Rows show its day and hour beside it; headings, menus, sentences and tiles say the hour with the name, so lists, the player, other devices and the home screen tell two of them apart.
- Fixed in the TV app: "Undo" of a canceled reminder no longer writes over one that was set since.
- Fixed in the TV app: "Undo" after a change to channels, such as listing times, gives back exactly what that change took and leaves what was changed since. Resetting channels and changing a logo you added have "Undo" too, and the question before a reset no longer says that it can't be undone.
- Fixed in the TV app: a household group is not deleted when what was in it could not be read as its menu opened.
- Fixed in the TV app: "Change listing times" of a group moves the channels that were in it when you opened it, and not one added since.
- In the TV app the menus of a recording by time say "Stop recording this time slot", and no longer "this series".
- Fixed in the TV app: "Remind me" while reminders could not be read no longer names a warning time that a reminder which was already there does not have.
- Fixed in the TV app: where the settings are locked, "Try again" under "Start early" and "End late" asks for the PIN.
- Fixed in the TV app: "View all episodes" leads to where the episodes stand after their series has ended, or is left out, and "Stop recording this series" says why when it cannot.
- Fixed in the TV app: when recordings, household settings, Trakt or OpenSubtitles cannot be read again, the page says so, with "Try again".
- Fixed in the TV app: what arrives in Recordings no longer pushes the first upcoming recording under the tabs.
- Fixed: a movie that goes on in the middle now and then asked the provider for the wrong place first, and began a little later for it.
- Fixed in the TV app: a row that arrives while "Add a picture" is open no longer takes the ring's place, so OK adds what you had selected.
- Fixed in the TV app: "Earlier on these channels" gives its hours on this TV's clock, also when the TV is in another time zone than your household.
- Fixed in the TV app: on Home, the second button of a movie in progress ("Start over") is no longer cut short, and the time left is said once.
- Fixed in the TV app: History's Clear button is no longer cut off while the small picture is up.
- Fixed in the TV app: a reminder over another app no longer covers Tallylamp's own small picture in the corner.
- Fixed in the TV app: "Remind me" on a program that starts sooner than your warning says "Right away", not "5 minutes before".
- Fixed in the TV app: playback statistics say "1 second behind live", and with large text a number stays on the line of its unit.
- Fixed in the TV app: a version's picture quality, such as "SD", is no longer said twice on its row.
- In the TV app "Identify button" on Remote buttons is light only while it has the ring, so it no longer looks like a second selection.
- In the TV app "Copy settings from another TV" is described by one sentence, the same on the setting and over the list of TVs.
- In the TV app the sheet for another app says "play the next episode", as Settings does.
- Fixed in the web app: an overlap with a recording that is called after its channel and time no longer says that time twice.
- In the TV app, "Play in another app: Always" and "Default player for other videos: Another app" are now one setting under one name, "Default player", with the same choices in Settings and in the player: Tallylamp, Another app for movies and shows, Another app.
- The note under "Record even if someone is watching" says in plain words what happens, in both apps: someone watching may be asked first and can then skip the recording.
- Fixed: a booking of a program's very hours under another name, such as "Movie night" booked by hand, is no longer taken for the program's own recording. What cancels it names it, with its hours. A name typed in small letters is still that name.
- Fixed in the TV app: what the guide says about a part booking stays above the hours of the grid, also under a long program name, at large text and with the preview off.
- Fixed in the TV app: a game's menu on Home and in search now knows what is booked of it. A game that is booked already offers to cancel it instead of "Record" again, and a stretch booked by hand is named there with its hours.
- Fixed in the TV app: "Record" no longer turns into "Cancel recording" under the ring when another device books the same program while a menu, a sheet or a page is open, so one press cannot take away what somebody else has just booked.
- Fixed in the TV app: a page or sheet that could not read from your server offers "Try again" everywhere, among them a series page, the profile page, Settings (online services, server version, locks), a program's details, the player's Details and the dates of a new series.
- Fixed in the TV app: a locked channel opened by PIN under "Ask every time" names nothing once you have gone on from it. Recent channels, the last channel, the channel list, the guide, search and Home no longer show what was on there, and the PIN pad stands over no program title when you go back.
- Fixed in the TV app: Undo, and a deletion that waits for its Undo, act on what is there now. A recording, series or list that another device changed in those seconds is left as it is and you are told so, a sentence with Undo goes once what it speaks of was changed elsewhere, and a "Cancel recording" drawn earlier no longer takes a booking made since.
- Fixed in the TV app: a stretch booked by hand, such as the last fifteen minutes of a program, no longer passes for all of it. The guide marks it as a part and says which hours and by which booking, Record books the whole program, and what cancels a booking names what goes.
- Fixed in the TV app: after you take something off the Watchlist, the top of the page no longer keeps naming it over an empty list, and it counts again after Undo.
- Fixed in the TV app: a saved recording that is named after its channel and time says the time once when you open its form, and saving a change takes the old time out of its name.
- Fixed in the TV app: the sheet for "Buttons as in TiviMate" or "Default buttons" says that a long press with nothing of its own was the same as a short press, not "nothing".
- In the TV app that sheet shows every change also with large text: press Down on its buttons to see the rest.
- The TV app says of a saved movie what the web app says, and names your provider connection.
- Fixed in the TV app: after the PIN for a locked line under Settings, the ring goes to what took that line's place, not to a line above it that acts at once.
- Fixed in the TV app: on Recordings, the panel at the right no longer says "OK to change or cancel." while the ring is on a button or a tab.
- Fixed in the TV app: Home no longer says "Playing" under a small picture that says "Paused".
- Fixed in the TV app: with large text, a long value under a setting's name starts where the name does, also on its second line.
- Fixed in the TV app: while a reminder or a question stands in the corner, a sentence in passing shows at the top, not on the line you have selected.
- In the TV app, "Record even if someone is watching" and "Allow auto-delete" no longer show a closed lock.
- The list of what can play beside something else calls what is already coming in "Streaming now", not "Playing on other devices": nobody else may be watching it.
- Fixed in the TV app: with large captions, two captions that stand side by side are no longer put under one another.
- In the TV app one title removed with "Select multiple" is named, and "Reset this setting" says what it clears in plain words.
- Fixed in the TV app: Home no longer goes back to how it was when the app started, for example when you turn on private watching.
- Fixed: a kind of movie or show that you turn off keeps its name in the list, "Action" and no longer "action".
- Fixed in the TV app: with large text, a setting's name is no longer broken in the middle of a word ("Subscriptio n expires"). What is chosen goes under the name instead.
- In the TV app a movie's page no longer says that it plays without a stream when the saved copy is another version than the one that would play.
- Fixed in the TV app: what somebody takes away ("Not for me", Remove from Continue watching) is told to your server in their name also when the profile is switched before its Undo has passed. It went to the profile that came next.
- Fixed in the TV app: digits typed into a PIN pad are no longer wiped when the message about your server goes away.
- Fixed in the TV app: a TV that starts while your server cannot be reached lets you in at the first try of the PIN once the server is back; before, the accepted PIN was taken back at once and nothing happened.
- Fixed in the TV app: the PIN page that shows before the app opens no longer says that your server cannot be reached after it is back.
- Fixed in the TV app: after the PIN for a change under "Remember PIN for", the ring is back on that row, not at the top of the page.
- Fixed in the TV app: a very narrow program in the guide ends with a whole letter, not with half of one.
- Fixed in the TV app: editing the channels of an empty group says that there are none, instead of opening a page with nothing to select.
- Fixed in the TV app: Back from "Change server" shows the same pairing code as before, not a new one that no phone has.
- Fixed in the TV app: the two-line rows at the foot of the side menu have room around their words, and break so that no word is left alone on the second line.
- In the TV app a movie with one version offers "Version details" under More, and no longer "Versions, choose which one plays".
- Fixed in the TV app: a PIN typed for one locked line under Settings, Household now loads all of them, not only the one that was pressed.
- Fixed in the TV app: what a form says about a name or a number, such as "That is the current name", goes away once something else is typed.
- Fixed in the TV app: a screen reader now reads what has been typed into a line, not only "Press OK to type".
- Fixed in the TV app: a screen reader now says whether a switch is on or off.
- In the TV app a menu that has scrolled shows a line under its title, and every "Try again" has the same sign.
- Fixed in the TV app: hiding the channel group you are looking at shows the next one, instead of the hidden group's name over no channels.
- Fixed in the TV app: with every channel group switched off, the guide says so and offers "Show or hide groups", instead of standing there with nothing selected.
- Fixed in the TV app: the menu at the side no longer leaves the channel groups' numbers sticking out beside it.
- Fixed in the TV app: a look at the channel groups no longer leaves the guide half an hour earlier than it was.
- Fixed in the TV app: choosing the time under "Remember PIN for" that is already set no longer asks for a PIN.
- Fixed in the TV app: a recording stopped within the minute it began has one time beside it, not the same time twice.
- In the TV app the choices for starting early and ending late say "1 hour" and "2 hours", not 60 and 120 minutes.
- Fixed in the TV app: a sentence in passing that trails off, such as "Saving reminder…", no longer gets a full stop after that.
- In the TV app a custom reminder without a name is called after its channel, and Recordings no longer describes at the side a recording that the chosen tab does not list.
- In the TV app a reminder that your server refuses is named, and an overlap with a recording called after its hour no longer says that hour twice.
- Fixed in the TV app: a sentence in passing no longer lies on a reminder or a question that stands in the corner.
- Fixed in the TV app: what is being recorded says until when on this TV's clock also when the household is in another time zone, and the row and the question to stop it name the same hour, with the time it runs late.
- In the TV app a recording conflict names itself once, what overlaps a recording is read whole in its row, and the notes about a recording end as sentences do.
- Fixed in the TV app: turning the minutes of a time or a duration no longer moves the hour with them, so an hour that was set stays as it was set.
- In the TV app the form for a recording or a reminder says the channel and the hours once, labels the name, and its button lights up only when it has the ring, so one thing looks chosen at a time.
- Fixed in the TV app: a recording that runs over midnight gives its end on one line, "today" is written the same everywhere, and a time in a question no longer breaks before "AM" or "PM".
- Fixed in the TV app: the list of versions of a movie that has only one no longer says so twice.
- In the TV app, after changing all remote buttons at once it says so in a sentence, not just with the name of the choice.
- Fixed in the TV app: two-row captions in large letters no longer lie on each other.
- Fixed in the TV app: closing a sheet with Back after a while no longer takes the player controls away with it.
- Fixed in the TV app: a button you gave another action for full screen (Rewind for the audio track, say) does that while a movie or a recording plays too, unless you gave it one under Player controls.
- Fixed in the TV app: a long sentence in passing, such as a warning from your server, is shown in up to four lines instead of being cut after two.
- Fixed in the TV app: a channel that takes long to come no longer covers open player controls with its loading card, where the next OK pressed a button nobody could see.
- Fixed in the TV app: subtitles keep their chosen size above the banner and the player controls, instead of shrinking with the room that is left.
- Fixed in the TV app: a child is no longer offered to change the player controls, which only an adult can.
- Fixed in the TV app: after leaving Android's permission question, or after a failed update, "TV app version" no longer says "Updating".
- Fixed in the TV app: the button that removes OpenSubtitles no longer shows the sign-out arrow.
- Fixed in the TV app: the small picture no longer cuts the name of a show short when something is said over it.
- Fixed in the TV app: while typing a channel number, long channel names take a second line instead of being cut.
- Fixed in the TV app: with large text, "Change buttons" and "Cancel" of a button preset lay below the screen.
- Fixed in the TV app: Back from a list of choices in Settings returns to the line that opened it, however far down, and Back from the remote's buttons returns to Remote, not to another section.
- Fixed in the TV app: with large text, the word "Changed" among the remote's buttons is no longer cut to "Chan...", and the sheet of a button preset keeps the names of its pages whole.
- Fixed in the TV app: a tile of an upcoming program no longer cuts the channel's name short to fit "Tomorrow 1:30 AM"; the time moves to the foot.
- Fixed in the TV app: the focused letter of Search has a ring like every other key, so it no longer looks like a second selection beside a light button.
- Fixed in the TV app: the way back under the clock no longer cuts the name of a game short.
- Fixed in the TV app: an empty History says that episodes appear after 30 seconds, as movies do.
- Fixed in the TV app: in History, showing only channels left every movie and episode in the list.
- Fixed in the TV app: the menu lines that remove a lock show an open lock, and no longer the same closed one as "Lock".
- Fixed in the TV app: while editing multiple channels, the head of the guide says how many are selected, and not only a number of channels.
- Fixed in the TV app: the buttons above History stand in one line; the round one no longer hangs below the others.
- Fixed in the TV app: the activity log no longer says "4:18 to 4:18 AM" for something that was over within a minute.
- Fixed in the TV app: in Locked channels and groups, something that was just unlocked shows an open lock and no longer a closed one.
- Fixed in the TV app: after choosing several in the watchlist, the ring goes back to "Select multiple" and not to whichever button now stands where it was.
- Fixed in the TV app: removing one thing from the watchlist with a long press offers Undo, which puts it back where it was, as removing several already did.
- Fixed in the TV app: when the time of a PIN is over, what it opened shuts by the clock and no longer waits for your server's answer. Settings that need a PIN ask again once nobody has pressed a key for a minute; before, they stayed open for as long as the page did.
- In the TV app a recording that lost its hour to another one has a warning sign in the guide, on games and in menus, not the mark of one that will be made, and one that has no picture yet says "Waiting to record".
- Fixed in the TV app: a game knows its recording by the game it was made for, so one without a start time is marked too, and a neighbor's recording is not taken for its own.
- Fixed in the TV app: Undo after moving channels between groups puts back those channels alone, and saving a list of your own keeps what another device has changed in it since.
- Fixed in the TV app: Back in the guide's groups, right after leaving an empty group, opens the group the ring is on and no longer leaves the guide.
- Fixed in the TV app: moving along the tabs of Recordings (and of Events and the remote's buttons) keeps the ring on the tabs, instead of jumping into the list as its rows changed.
- Fixed in the TV app: when a sheet cannot read what it is about, the ring goes to "Try again" and no longer stays on "Close".
- Fixed in the TV app: an empty list of favorites no longer offers to reorder it, which opened a mode with nothing in it and no ring.
- Fixed in the TV app: with something on, Home, search and Recordings no longer draw themselves again several times a second while nobody presses anything, which kept a weak box busy.
- Fixed in the TV app: the guide said "Will be recorded" about a program that lost its hour to another recording. It says "Recording conflict" now, and "Waiting to record" while a recording waits.
- Fixed in the TV app: choosing several in the watchlist no longer ticks protected recordings, which it cannot take off, and Back ends the choosing.
- Fixed in the TV app: Undo of a settings reset (and of a new group order, copied settings and remote buttons) gives back only what that changed, so a choice made after it stays; a refused hide, genre, device or Trakt switch goes back alone.
- Fixed in the TV app: every time of a recording is on this TV's clock, with the day where it differs, also when the household is in another time zone and over a change to daylight saving time; a repeat says when it comes next. A rule by the clock no longer offers "Never", which made one more recording and left the rule running.
- The TV app says of a recording what the server says will happen (a conflict is read in full, and the priority choice warns before OK), calls nothing saved, added, marked or canceled before the server has taken it, takes a refused change back alone, gets exact watched marks and watchlist entries back with Undo, sets no alert for a moment that has passed, and saves only the preferences that were changed.
- A screen in another time zone than the household can say a recording's times on its own clock: every server sentence that names a time of day also goes out with the moment (`clashTimed`, `sayTimed` and the others, docs/API.md "Times in sentences"), and `Boot.zone` names the household's zone.
- "Record even if someone is watching" says the same in the web app, the TV app and the server, and asking for a series no longer says that every new episode will be recorded.
- The TV app's device tests fail when nothing is selected for more than a second.
- In the TV app a sentence in passing keeps off a sheet, a question and the PIN pad, and the playback statistics hide while the banner, the bar, a list, a sheet, a question or typed digits are up.
- In the TV app "Change server" lets you choose: the only server on the network is taken by itself on a new TV alone.
- In the TV app Movies and Shows say there are none only when your server says there are none, for a child too; with titles and no shelves they offer "Open Everything".
- In the TV app "Channel rows" says "Up to", "Show channel logos" stands on while neither names nor numbers are shown, and settings, updates and the log preview say what happens in plainer words.
- In the TV app the player for one channel or title is a choice of three (same as other videos, Tallylamp, another app) that says where it will open, also when everything else goes to another app.
- In the TV app "Visible groups on this TV" turns the same thing off and on again; groups hidden for your profile stand apart, are restored there, and say so when the server refuses.
- In the TV app taking a lock off says that it is for everyone before it is done, a child or group lock says what it asks of a shared TV, and a PIN of one's own is offered as one of two ways where another adult has one.
- In the TV app a name, a number or a PIN that was typed stays in its form until your server has it: a refusal is said under it and it can be sent again. A read that fails (a channel, a group, its feeds, its guide, a channel or show search, an episode list, your own lists) says so with Try again, and is no longer shown as nothing found.
- In the TV app no row of the bar, group of the guide or sheet is left with nothing to select: an empty row of recent channels is passed over, a row with every button left out has "Customize player controls", an empty group puts the ring on the groups, and a sheet that is loading, or could not, has Close (and Try again) under it.
- In the TV app a Trakt switch, a genre or a hidden channel that the server refuses goes back by itself, and what was chosen meanwhile stays.
- In the TV app the ring stays on something whatever goes away: a warning that takes the place of an Undo gives the ring back to what it came from, and a row or a line that is taken away hands it to the nearest one that stays, not to the first.
- Fixed in the TV app: with large words or screen margins, "Schedule a recording", what "Default" comes to under "End late", and the help beside "Automatic backups" are no longer cut off.
- Fixed in the TV app: a long sentence on the card of a channel that is opening takes a second line instead of being cut off.
- Fixed in the TV app: with large words or screen margins, the menu at the side no longer squeezes its Settings entry to a sliver under the lamp.
- Fixed in the TV app: with large words or screen margins, the help beside the start-up settings in Settings is whole again, down to what a long press does. The small picture makes way for it there.
- Fixed in the TV app: with no other device to send to or bring from, the player's Devices sheet has a Close button under the ring instead of nothing, and when the list does not load it offers to try again.
- Fixed in the TV app: "Give this device priority" says that it can also stop a recording; copying settings says that it replaces all of them; the group order no longer says that All always comes first; volume adjustment no longer says it is for one channel; and the automatic backup says that recorded video is not in it.
- While a channel opens right after your server has restarted, the TV and web apps now say that your server has only just started. They said the provider had.
- Fixed in the TV app: a tile of the app's row that was copied to Watch Next by hand leaves the box's home screen once its channel is locked or hidden, or its movie turns out to be for adults.
- Fixed in the TV app: the form for one recording no longer says that late-night programs get at least 10 minutes. The server does that for what repeats, and the form now says it only there.
- Fixed in the TV app: when a reminder comes while the card says who has the stream, the two stand beside each other and neither covers the other.
- Fixed in the TV app: with Android's own corner picture a reminder stands over the other app in full, not as a sliver as narrow as the corner; where Android lets nothing lie over other apps, the box says it in a line of its own.
- Fixed in the TV app: captions, teletext and subtitles never lie over the banner or the bar, at either edge, also while it fades; subtitles that are pictures shrink to stand clear instead of being covered.
- Fixed in the TV app: after the settings' PIN has run out, Household, the recording defaults, the activity log, the program guides and copying another TV's settings ask for the PIN and then show what was asked, instead of repeating "unavailable"; deleting a group or changing many channels asks before it starts, so that Undo still brings everything back.
- Fixed in the TV app: a sheet that cannot load says why and has "Try again" under the ring (devices, feeds, rename, number, logo, listing times, episodes, schedule, other airings, searches and lists), and a title offers no empty list of versions.
- In the TV app "Add a program guide" is a line the remote reaches, removing a guide asks first, and the credit under subtitle offers and the next dates of a series are no longer cut off under the last line.
- Fixed in the TV app: the focus ring is whole on the first and last tab, the first filter and a sheet's text field; times over noon or midnight are said to their end; and no line of words loses the foot of its letters.
- Fixed in the TV app: only what can be taken off is chosen on the watchlist and Back ends the choosing; Movies, Shows, a wall and History no longer call what a choice has hidden "nothing", and History's way back clears every filter.
- In the TV app a version says each thing once, and the words for the group order, late endings (in the clock you chose), the sleep timer, lengths, watch time, remote codes, the log and the idle provider connection ("Nothing is streaming") are plainer.
- In the TV app the lead on Home keeps all its buttons whole with large words, and a game on the board keeps its teams' names whole, with how far it is under them.
- Fixed in the TV app: a sheet with nothing to choose in it (no other TV to copy from, nothing hidden or locked, no activity, no airings) has a Close button under the ring, instead of leaving the remote with nowhere to go.
- In the TV app all the sections of Settings stand whole beside their settings, "Same as last time" names every picture it brings back, a sheet over the picture is no longer read through by the words of the small picture, and the row of recent channels speaks of removing one only where there is one.
- In the TV app the locks, online services (Trakt and OpenSubtitles), the log and the licenses are in plain words too, every menu says "Long press OK", and lengths read "41 minutes left" and "1 hour 5 minutes", as the server and the web app write them.
- In the TV app what a switch does is read whole in every sheet, a long name in a reminder has three lines, and Delete is where the ring goes when several recordings are chosen.
- With large words in the TV app the banner keeps room for the name of the episode.
- In the TV app the forms for a recording and a series keep what they come to and their button at the foot while the rest scrolls, so the button is never cut off.
- On the Recordings page of the TV app "Record a series" and "Schedule a recording" have a line of their own, so neither is cut.
- In the TV app the name of the button in focus stands on a plate of its own, a row of more buttons than fit moves by whole ones with an arrow for the rest, and why a picture stands is said on a solid ground.
- Everything over the picture in the TV app is worded plainly, from the control bar and its sheets to several pictures, subtitles and other apps. The sheet of versions says when there are none and its button closes it, a sheet about what was on closes when nothing is, the button for the audio delay opens at the delay, and what plays at once during a conflict is shown as cards of one size.
- A reminder in the TV app is seen with the picture in the box's corner too: it stands over the other app, and OK on it brings the channel to the whole screen. It says "Remind at start" and "Dismiss".
- Recordings in the TV app are worded plainly ("Record a series", "Schedule a recording", "Start early", "End late"). The page keeps the tab that was chosen when others come and go, "Show all upcoming" keeps what is being recorded in view, and a start, an end or a number of days that was set on another device is among the choices.
- The TV app names what a remote button does in plain words ("Preview next channel", "Audio delay", "Playback statistics"), so each still reads whole in the list of them.
- In the TV app a guide without its small picture shows what is chosen on the whole screen at once, instead of starting it where nobody sees it.
- In the TV app a canceled reminder can be taken back with Undo and a set one says so beside its button; the guide shows only as many rows as two lines of large words fit; the menu at the side lies over the guide's groups instead of squeezing
  it; beside a smaller picture what is on stands under the picture; and the buttons of a title stand under its facts.
- The guide, Home, Movies, Shows, a title's page, search, the watchlist, history, games and the changes of channels and groups in the TV app speak plain US English: your server and streaming in place of the house and the line, versions and channel
  feeds in place of copies, Watchlist in place of My list, and menus that say what a press does (Cancel reminder, Reset start screen to Home, Try channel).
- The TV app's settings are in plain words, each with what it does and whom it holds for (this TV, your profile or everyone), in thirteen parts in a new order. "Start screen" says in which order the app decides what it opens with. Settings that mean nothing until another one is on stand only then, and "Scores and results in names" is gone, because nothing read it.
- Fixed in the TV app: a switch that needs Android's permission waits for it instead of standing on and doing nothing; a recording default or a hidden channel that could not be saved is put back, and what could not be read says so and can be tried again; the connection is only called free when the server says so; OK in the guide fills the screen when the preview is off; "Switch to" a profile goes to that profile; the list of who was watching has no stray comma and no dead OK.
- The TV app is easier to read from the sofa: one set of text sizes, wide only for names and headings, nothing under 13.5 points; "Text size" makes lines higher with larger words; a sheet over a page dims it and has an edge; menu lines take two lines and put a long choice under its name; a picture that is not playing takes no room.
- Found by using the TV app like somebody who comes from another one, and fixed there: one press of Left or Right no longer takes away or sets every favorite, or hides every channel, while channels are ticked (all and none are in the menu of a held OK, with Undo that brings
  back their order too); where nothing is on, or a channel does not come, no key opens a bar that nobody sees, and Play goes on with the last channel; the button for watching privately goes off when it is turned off; the history opens on its newest line; Back from an episode
  leads to the one that was on, and the player says which one that is ("S1 E3"); a movie that is over is not offered to be resumed.
- In the TV app the menu of a held OK has "Add to favorites" right behind Watch, what a household changes about a channel is behind one line, Up from the first line leads to the last, and Left and Right go from part to part. The PIN pad says when to press the check mark. Hidden channels can be shown
  again all at once.
- Fixed in the TV app: Undo of a change to many channels, or to a group, goes back to how it was and not to the opposite of the change, and a locked group that is deleted and brought back is locked again.
- Fixed in the TV app, about locks and watching privately: a channel that a PIN had opened "until the app starts again" is closed before anything plays at the next start; a PIN for the start that was set meanwhile stops what had come on; the pad cannot be passed with Home and a pulled cable;
  a reminder over another app names nothing on such a TV; the copy of the guide on the box says nothing of what is on locked channels; what was watched privately and failed is not written down; a private evening is over at the next start also when the network comes late; a child who is
  chosen on a TV where a grown-up had watched privately can play.
- `GET /api/channels/{key}?back=24` has the programs of so many hours before now, also where a channel has no archive: whoever moves its listings sees what would be on. What plays behind a PIN names itself in the lists of that screen for as long as it plays (`lock: "open"`). A screen that
  waits for a PIN at its start has nothing playing any more. `PUT /api/private` with off is for whoever is on the screen, and `Boot.screen.private` is false while a child is.
- The Next key counts an episode as watched only when half a minute of it was, so going through a season with it marks nothing. The question while a recording has the line says that the other channel has to wait.

- The TV app has locks: a channel, a group or many of them are locked from their menus and in Settings, and ask for a grown-up's PIN, on one pad for everything. After it the same request goes out again by itself, so one press leads to the picture. For the arrows a locked channel
  is a stop like any other; whoever picks one and leaves the pad has lost nothing. A PIN can be asked for when the app opens, with nothing of the house behind it, and before the settings; what it opens stays open for that once, for 10 minutes to 2 hours, or until the app
  starts again. The lock on the settings is the house's now and no longer the TV's own.
- Channels and groups are changed with the remote: names, numbers typed with its digits, logos, a time offset that shows what would be on now, any group in an order by hand (with digits to a place), favorites in front or alone, groups for the whole house, and many channels at once. How it came is
  always one press away, and each can be taken back.
- The TV app lists the provider's groups right behind Favorites, Recent and All for whoever finds channels by them (Order of the groups), keeps groups for adults out of sight until somebody asks for them, lists the channels that have no guide, and renames, reads anew and removes program guides.
- A list of the guide says where the provider has it in its own order (`Scope.place`), and `DELETE /api/unlock?what=settings` closes the settings behind whoever leaves them, while what else a PIN has opened stays open. The synthetic
  provider has a second guide (`/another/guide.xml`), and groups for adults when it is started with `-adult-groups`.
- The TV app shows several pictures: a small one in any corner over the full picture, or up to four beside each other, with the sound going along with the ring or staying with one. The small one and the large one change places without a break. What is offered
  is what the house can really show beside what is on, and the last set comes back with one press. Every menu of something that plays can put it beside.
- The TV app can watch privately, from the buttons over the picture and from Settings: nothing is kept in the house or on the box, the clock has a mark for as long, and it is over when the app is opened again unless somebody wants it to stay.
- The TV app can hand what plays to another app of the box, such as VLC: from the buttons and from every menu, once or always for a channel, for movies or for everything.
- In the TV app a program from the past goes on into the next one without a wait, and "Still watching?" can be asked after 15 or 30 minutes. The picture over other apps has a button of its own.
- Of several pictures on one screen the small one can be made the large one: it then gets the line like any press, and the other stands beside it (`PlayRequest.front`, `Beat.front`). `GET /api/play/{id}/beside` says when any channel may
  still come in beside what plays (`free`).
- Whoever's private picture was ended by somebody else no longer reads that its place is saved, because nothing of it is.
- In the TV app a movie or an episode gets the subtitles it lacks while it plays: searched for at OpenSubtitles, or as a file from a phone, or from the box where it has an app for files. They are on with one press and the picture never
  stops, and one that the house keeps can be removed, and brought back for six seconds. Words stand above the banner and beside an open sheet, so that they can be read there too.
- In the TV app programs can be saved for later and stand on My list with what can be done with them now, a whole kind of it is emptied with Undo, the history plays again what can still be had and can leave out the rest, and a search shows
  every channel, movie and show it finds and not only the best twelve.
- In the TV app a single recording can go by itself after some days, for one or for the whole house, the page of recordings has its order at hand, and a channel's menu records at a time, once or again and again.
- Settings, House in the TV app says how many connections the subscription allows, connects an account at Trakt with a code, and has what is left of the day at OpenSubtitles. The licenses of everything in the app are there in full.
- The TV app keeps a log of itself that names nobody and nothing that was watched. Somebody can read it and leave it with the house, and when the app ended by itself the house, if it is in the same network, is told at the next start
  (a switch in Settings, About, which is on).
- Fixed in the TV app: a menu opened by holding OK in another menu took the release of that OK for a press on its first line.
- The TV app reads teletext subtitles, each page a track of its own, with the letters of its country and a color for each speaker. Subtitles the house keeps for a film come, go and move while it plays, and the picture never notices; one
  that does not load no longer stops the film.
- `cmd/fakepanel` has channels whose words can be read along: captions of both kinds with and without a table that names them, DVB subtitles and teletext. Its account says when the subscription ends and how many connections it allows
  (`-expires`, `-connections`).
- The TV app has "Buttons as in TiviMate" beside its own, in Settings under Remote: one press shows what would change, and another changes it, up to Play held in the guide, which opens what is under the ring in another app. Play held
  over the picture goes back to live, and a short press of Play still answers as the key goes down.
- Fixed in the TV app: in a group of thousands the arrows went through the wrong part of it when a second channel was picked before the group had come.
- In the TV app a locked channel can stand beside another picture and play in another app like any other: the same pad asks. A recording has one menu, on its own page as on Home and in a search, and an episode and the page of a title have the
  lines for a second picture and another app too.
- In the TV app a box that slept with a movie on the screen shows it again where it was, standing, whatever became of its session meanwhile (the house started anew, the address expired), and one press goes on. A movie that waits longer lies on
  its own picture with Resume and Back to TV. It takes no line that somebody has.
- In the TV app the first picture of a channel stands a moment longer where the sender is slower than it plays in its first seconds, and then goes on without another stop. Ten seconds back are there at once, because what was just played stays in
  memory, and a far jump in a large movie ends at the nearest whole picture instead of fetching up to ten seconds of it for one frame.
- An app of ours that was ended, or replaced by another one, on the same box is not asked about any more ("Sam is watching ESPN on the old app"): its session ends after the first beat that does not come.
- In the TV app "Black" and "Its last picture stands" between two channels begin with the press and not when the house has answered. Settings, House says how many hours live TV goes back, and changes it. Radio names its program once, and in the small picture of a page it is its logo and not a black field. The
  last row of a page of rows stands where the others do, with nothing of the row before left above it.
- Found by going through all of the TV app in an awkward house: a channel, a movie or a show whose kind has a word that is newer than the app is taken for what it is, so the arrows go on from it and a show keeps its episodes; a tile whose picture
  nobody can read has its name on it; years and ratings that cannot be are left out; a sheet about what is on does not open when nothing is. The house calls a channel without a name "Channel 1234".
- `cmd/fakepanel` can be awkward (`-awkward`: rows twice, names that are empty, endless or in any script, impossible times, pictures of 8000 pixels, 400 episodes), empty (`-scale empty`), and stand in front of a house and answer with words nobody
  knows (`-house`). It also sends radio, two pictures in one stream, a picture that freezes and a channel that is slow in its first seconds. `app/evening.sh -A` goes through every page, menu and sheet of the TV app in that house.
- A value that is past an end of a stepper stays as it is when the button that is off is pressed.
- The design notes say where the playback statistics stand on an upright screen and how the events board treats long names.
- The browser test of the playback statistics says what lies over the title within seconds, where it ran into its time limit.
- TV mode in a window as narrow as a phone keeps its top bar within the window: the places take a line of their own.
- Events: a long team name takes a second line on the board instead of being cut, and a TV with long names among those shown has wider columns and fewer of them.
- On a phone or a tablet held upright the playback statistics stand under the player's buttons, where they lay over the program's title and the buttons. The walking robot of the browser tests walks a tablet too.
- Subtitle size is a percentage from 50 to 250 in steps of 25 in the player too, with the same stepper as in Settings (the player offered five fixed sizes). A size set elsewhere is shown as it is until you change it, and at either end the button keeps the focus.
- A preference changed twice keeps the later choice, also when a reload sends the two saves beside each other and the older one reaches the server last.
- With Data saver, or with 720p or 480p chosen, a converted movie never takes more than its original. One just over 3.5 Mbps could be sent at up to 4.5.
- The web app's tests of the PIN pad and of Home no longer ask anything of localhost:3000.
- Versions says which one is selected by default, where it said "Playing now" over a title nobody had started, and marks a recording made in a movie theater again. The server says it in a field of its own.
- With the 24-hour clock on, the download schedule reads "02:00" where it read "02", and the recording and scheduling hints and the question of who gets the connection say their times the same way.
- Importing favorites puts each choice beside its name, without a second heading and line. Settings, Storage and recording keeps what is used with its limit, "Show all" is as wide as its words, and Trakt's Save waits until something changed.
- Names are the same in every place: "Start early" and "End late", "Use device theme", "Sign out of this device", "TV app username", and in first run "Languages and regions", "Default languages" and "Channel regions".
- Subtitle timing says "0.5 seconds". Activity, the recordings list and the quality notice go on in small letters inside a sentence, and two devices of one name keep "their place", not "their places".
- Over the player, Other devices reads again what each plays when it is opened. In TV mode the hints and channel names before a search are no longer cut.

- Done, Escape and Back wait for the last save of a sheet. A refused one keeps the sheet, what was typed and the cursor; Edit channel offers to discard it.
- The web app says a change is done, and offers Undo, only after the server has taken it; a refused one goes back with only the reason, also on switches and choices in Settings. Undo gives back what was there, a single episode's mark has Undo too, and every way to record shows the server's sentence about what will happen.
- Where a device asks for an adult PIN for household settings, no page under Household shows anything until it is typed, and the backup download asks first instead of saving the refusal as the file.
- The server can give back exactly what a press wrote over, in one step: with `?undo=1` a watched mark, or a favorite, watchlist entry, rating or followed team that is taken off, answers with an id for `POST /api/undo/{id}`. Without it nothing changes for an app.
- Asking for a recording answers with what the server will really do: a conflict and which one has priority, a later save from catch-up, or that something else is streaming. The Activity sheet no longer names a recording that has no room as the next one.

- Deleting something no longer takes away a change made while its Undo was still offered. A recording, a series, a channel list or a household group that was changed meanwhile, on any device, stays, and the web and TV apps say "was changed meanwhile, so it was not deleted". That holds on a slow connection and while the page is being left, also for a list deleted from the guide, an empty list, and a recording that was just stopped and kept. Of several episodes only the changed ones stay, and both apps say how many. "Stop and delete" and "Cancel recording" on a menu that was left open leave such a recording alone as well, as does a cancel of a showing that has since been made part of a series. What you changed yourself just before is no reason to refuse. The server does the comparing: things carry a `stamp`, a DELETE sends it back as `?stamp=`, and a request without one works as before.
- Fixed in the web app: settings forms write back only what was changed in them. Channel groups showed an empty form before they had loaded, or after a failed read, and applying one switch could clear the saved prefixes; the form now waits and offers "Try again". The provider connection, the subtitle and Trakt keys, a profile, the names of other TV apps, a series rule and the channel lists of a channel likewise keep what was changed on another screen meanwhile, and so do moving a channel within a list, which could remove one added elsewhere, and "Record even if someone is watching", which sent the recording's old hours back. Editing the rule of a series on a locked channel asks for the PIN first, where saving could replace the rule with "Locked". `PUT /api/profiles/{id}` and `PUT /api/services/trakt` keep what is left out.
- With the browser's text set large on a short phone, the picture of Home's first card no longer fills the first screen.
- With large text on a short phone, Home's first card shows the whole sign of a channel: its foot, with the name, no longer lies behind the words below it.
- With the browser's text set large (150% and 200%), more of the web app is read whole. A phone's menus are as wide as the window and show a long name in full, and renaming or signing out a device and revoking an API key stack their buttons under the words. Settings breaks none of its page names, cities stand with their own station counts, favorites and upcoming recordings keep their names on phones, tablets and laptops, a series sheet shows the chosen channel and scrolls as one on a short phone, and the places beside the library scroll on a laptop. On a narrow phone a page's name stands under the top bar once scrolled. A keyboard finds what it has reached clear of the bars, and the end of a page scrolls clear of the small player on a computer.
- A recording that runs shows the whole channel name on its card, and a long name over a phone's menu no longer lets the top of a third line show.
- Fixed in the web app: Undo after recording a game could cancel the booking another person had made of it since. Undo now takes back only what its own press made, and a sentence with Undo goes once that was canceled, changed or deleted elsewhere (recordings, stars, the watchlist, reminders, channel edits, lists). Something that waits to be deleted is left alone when it was changed meanwhile, and "Cancel recording" on a menu that has been open cancels the booking it was drawn for.
- A recording that keeps only a stretch of a program, such as fifteen minutes booked by hand, no longer counts as the program: the program's sheet goes on offering "Record", which now records the whole program also when the stretch begins with it, a cancel names the booking it takes away, and a game, search and history no longer treat the stretch as the whole. That holds also for a stretch named after the program, and "Record" on a game with a stretch booked on another of its channels records it there instead of ending in a recording conflict.
- With the browser's text set large (150% and 200%), Home, the guide, search and the player keep their words and buttons on the screen. The guide takes its narrower layout, the reader's buttons and the clip panel no longer leave the window, search's best answer keeps its name, Home says the whole time left, the player's controls stay in the window and the upright player scrolls, and menus, sheets, notices, questions and the mini player fit a narrow phone. At any text size, a very low window leaves the description out of the guide's narrower reader, and the upright player's channel list keeps room for a row. A button of the guide's reader keeps its words (only one that names a booking may end in dots, with the booking's sentence beside it), a window too short for a row of the grid shows the guide as its list, a picture no longer grows with the text, a page's name has a line of its own on a narrow phone, and what was typed into search can be read there. The next episode's card lies on the picture wherever it would cover the player's buttons, also on a small phone at the usual text size, and a narrow computer's bar says what is playing in full.
- Fixed in the web app: signing out, or choosing a child's profile, could leave the page where it was ("Couldn't load the devices", or what the one before had open), because a sheet that closed at the same moment called the new page off.
- History keeps its chart in its card on a small phone and the time of a row on one line on a TV, and its menu says "Watch live" for the channel beside "Watch again" for the program.
- A title page says "Plays without using your provider connection" only where the saved copy is the one that plays, and otherwise that another version is saved for when the connection is in use. A game is no longer marked as recorded by the recording of another game on its channel.
- Events does not say a sport twice any more ("Basketball" over "Basketball"): games of no league stand under their sport without a second heading, and as "Other" beside leagues.
- A screen that asks for a PIN every time asks again when somebody comes back to a locked channel after watching something else. Before, the channel stayed open there for two minutes whatever was watched meanwhile.
- In TV mode the guide keeps the words about a program beside its picture in a window that is not as wide as a TV, where they were cut or gone, and a taller window shows more channels.
- The recording of a game with no start time is marked on its tile and can be canceled there after a reload and on every other device too. A recording says which game it was asked for (`event`).
- The bar under the guide has a space between "Will be recorded," and the channel, and room for two rows of buttons. In TV mode Keyboard shortcuts and Open-source licenses are found with their headings in sight, and a page with tabs opens on its own tab.
- In the web app, two tabs of one browser stay together: what you mark or change in one shows in the other, and switching profile or locking in one does so in all of them, taking the earlier profile's notices and Undo with it.
- Playing in a second tab tells the first that "This device switched to" the other channel in another tab, and offers to resume, where it said the channel was not available.
- Undo on a channel list puts back only the channel that was taken off, and leaves what was renamed or added since. Renaming a list keeps the channels it has by then.
- In the web app, when whoever holds the provider connection stops while you are being asked about it, the question closes and what you asked for plays.
- In TV mode a remote can set the time of a weekly schedule and of a recording, with steppers for the hour and the minutes.
- In TV mode the highlight stays when what you pressed goes away, returns to the program after its details are closed, and to "Channel list" after the list is closed over live TV.
- "Stop stream" during a recording or a save to the server says that it ends it and what is kept, and the Activity log has one entry for a stopped recording, where it had a second one for "Your server".
- A recording that has not begun is canceled, not deleted: the web app offers "Cancel recording" and the TV app "Don't record it". A list of signed-in devices that can't be loaded says so with "Try again".
- Undo no longer takes away what was already there. History, recordings, "watched lately" and what another device plays carry your favorite, watchlist, watched and rating marks, and adding something that is there already offers no Undo (`?undo=1` on a `PUT` answers with an empty id then).
- In the web app what you press gives way to what the server says once it has answered: a recording canceled here and booked again on another device shows again, and so do the other marks, switches and choices changed elsewhere, also after a lost connection. A star, a watchlist button or a followed team goes by the server's word too, so the player and search results do not fall back to how they stood before the press.
- In the web app a new press on something takes away the earlier notice about it, so "will be recorded" or "Added" no longer stands beside its opposite with an Undo of its own.
- A change to the household's settings shows on every open page at once, in the web app and on the TV. A page left open showed the old value, and the next step on it put the old value back. A device name being typed stays, and saving it no longer forgets a name given meanwhile. A `changed` event with `what: "house"` says so.
- With the browser's text set large, the web app's top bar and tabs keep every button on the screen (on a phone the tabs are their pictures alone), a schedule puts each program's name under its time, the channel page is one column, and the guide's list and favorites leave the pictures out so that names are whole. The buttons of Home's lead card keep their words.
- On a narrow phone the reminder notice's button goes under its sentence, and a logo in a list no longer lies over the name beside it.
- Why a recording is incomplete or was missed is written under it on every screen. A phone showed only a warning sign.
- On a TV, Home shows the whole name of a team you follow.
- The guide's bar under the grid has a space after "Recording,", and Events offers another day only while This week holds something.
- In the web app, when the time of an adult PIN runs out, household settings, locked channels and the search shut at that second. They stayed on screen until the server had answered. Only what the PIN had opened is taken away: a page that shows none of it keeps its place, its open sheets and what is being typed.
- With a remote, one entry of the web app's history can be removed: it is in the row's menu, with Undo. A recent search can be removed from its menu as well, and one removed on a freshly opened page now leaves the list at once.
- On narrow phones the web app's rows say what they are: long names take two lines in history, lists, search results, schedules and teams, where some were cut to a few letters or nothing, and the Teams page is no longer wider than the screen.
- A screen reader hears what the web app's search shows: with one kind of result chosen it said that nothing was found. Lists that are still loading are no longer read as empty or up to date.
- In the web app's profile editor the question before deleting comes into sight together with its buttons, and the way back is called Keep profile.
- `Boot.locks.keyUntil` says when the one channel opened on a screen that asks every time shuts again.
- In the web app signing out never leaves you on a page of a device that is signed out already: a browser that is slow to clear what it kept is given two seconds, and the sign-in page clears again.
- In the web app the arrow keys reach every search result where a list is several across: Right stopped at the first one when only one kind of result was found, or one was chosen.
- In the web app's search a program can be added to the watchlist also when it is the top result, and on a TV from the menu of any result. Undo is seen by the button that was pressed.
- A movie that resumes in the middle no longer asks the provider for the beginning once more while its index is being read, which could cost it a second.
- Where the web app asks for a time, the sheet says it back by your clock (12 or 24 hours), which the browser's own time field may not follow. Schedule a recording says from when to when.
- Restoring a backup no longer turns notifications off or revokes API keys for the profiles the file still has, and wrong PINs stay counted.
- In the web app two quick presses on the same thing leave the second one: Watchlist, favorites, ratings, watched marks, recordings and settings are sent one after another, where the first could arrive last and undo the second.
- A planned recording is marked the same everywhere, in the words "Will be recorded", "Recording", "Waiting to record" and "Recording conflict": a game on the board no longer promises one that lost its time. A game's answer says which (`recordState`), and a locked recording still says that it overlaps another one.
- In the web app Settings, Channels shows a new name, number and order at once, keeping the filter and the place. Older pages of History, the walls of movies and shows, and the list of channels over the picture no longer show what has changed since they were read.
- In the web app a restored backup says so, a child's search of the settings no longer suggests "PIN", and in TV mode a long page that the search leads to starts at its top.
- A movie or episode keeps the subtitles you asked for: a version whose file is known to have them now plays also where it has to be converted. A later play could pick another version that plays as it is and had none.
- While somebody else has the provider connection, a movie or episode saved on the server plays from there, also where another version would come first. It asked for the connection instead, and a screen that comes first took it.
- With Data saver, or with 720p or 480p chosen, a channel converted for your device takes no more than the channel itself sends. Before, a format your device cannot play could come out at up to 9 Mbps.
- On a device that asks for a PIN at household settings, a result of "Find a setting" lands on its setting once the PIN is typed; the focus went back to the result.
- In the web app a link that looks like a button passes its press and its attributes on: on a locked device Download backup now asks for the PIN, and after pairing a device Done has the focus.
- On a phone, buttons under a sheet that do not fit beside each other take a second row, where each was squeezed until its words stood on three lines.
- In the web app a long notice, such as a recording conflict, has its words across its width and Undo under them; on a phone they stood in a narrow column.
- The web app's first script is within its size budget again: the subtitle size stepper no longer brings a helper into it.
- Asking for a recording answers with what the server will really do: a conflict and which one has priority, a later save from catch-up, or that something else is streaming, and for one that runs now until when. The Activity sheet no longer names a recording that has no room as the next one.
- In the web app a long name in the guide's list of channel lists takes a second line, so "All provider groups" is read whole.
- In the web app the command search offers Keyboard shortcuts only where there are keys, the community guides say plainly that listings may be wrong or stop, and a weekly schedule no longer suggests a show title as its name.
- A preference changed just before a reload of the web app shows its new value at once, also while the save is still on its way. If that save is then refused, it goes back to what the server has.
- On narrow phones no button in the web app has its words cut off: a long one takes a second line, "Mark all as watched" has a line of its own, and the next-episode card makes room for "Play now".
- In the web app no button lies over a subtitle: the captions measure what is over the picture (controls, the way back, the next episode, statistics, the second video, notices, the small player) and stand clear of it, smaller where there is no room.
- The web app's settings search offers a setting only where its row is: no more Hidden groups with none hidden, Reset feedback with nothing to reset, or Trakt switches without an account, and both switches of a connected account are found. The list of sections on a phone says what that profile and screen have, and several descriptions are plainer.
- Settings, Channels keeps the open tab and the chosen list in the address, so a reload shows what was on screen.
- In the web app the repeating rule of the Library is called "Set a weekly schedule", says that it repeats before anything is entered, and saves with "Save schedule"; on a phone a sheet's main button has twice the room of Cancel.
- A page of the web app says that there is nothing only after the server has said so: not from what the device kept from before, not for a list still on its way, and not for one sport or one language alone. It offers the other channels, languages or sports instead.
- Movies or shows too few for a shelf are shown all the same, in the web app and the TV app, where the page said there were none.
- In the web app TV mode in a window narrower than 960 px, such as a phone's, keeps the usual narrow layout. Before, columns lay over each other there and controls were out of reach. The arrows of a remote still come to everything, the tabs at the foot included, and the layout follows the window as it turns or is resized.
- On a television 960 px wide the words on a drawn poster, such as its year, stay at 13 px; they shrank to under 10.

- A row title takes a second line on a narrow sheet, and a feed with a wrong label reads "Labeled 4K, actually 720p50", as the server writes it.
- In TV mode the name under the player button in focus changes with it, so a paused picture no longer offers "Pause".
- A search hit for the household's groups opens the Groups tab again, and a toast about a locked recording starts with a capital.
- Editing a channel keeps a number typed while its name is still being saved.
- In the player the time on the knob and where the buffer begins are no longer printed over each other, a track no longer reads "English, en", and seconds are written out.
- A free provider connection reads "Nothing is streaming"; the Activity sheet names what is being saved from earlier, and a long set of actions under the guide wraps instead of being cut.
- In TV mode what the guide says about a program fits above the grid (six rows now), times stay on one line, the Settings names each keep a line, and a channel's name stays in sight.
- On a phone a row of tabs or chips fades where it goes on, and long program lengths no longer cut program names.
- Home says "Recording now" over a recording, where it said a bare "On".
- Events shows when a running game started, so team names stay readable; on a computer all of Settings is in sight beside the page; the watchlist counts its programs too.
- An empty part of the disk reads "0 MB", and Online services says "Not set up yet" where it said "Off".
- On a phone, names on the Saved on server and Watchlist walls take a second line instead of being cut.
- Settings, This device says when the channels and the household settings a PIN opened lock again, each with its own time.
- The web app writes every length of time in full, as the server does: "42 minutes left", "Started 25 minutes ago", "2 hours ago".
- A program's actions are called the same everywhere in the web app and the server: "Record series" and "Watch from beginning".
- Settings says "Saving…" while a change is on its way to the server and "Saved" when it is there.
- In the web app nothing leaves a narrow phone at twice the normal text size or with the largest subtitles: fields, steppers, long titles and chips wrap, and the Settings list scrolls to the open section also in TV mode.

- Every page of the web app's Settings speaks plain US English: sections are renamed (Appearance and playback, Recommendations, This device, Profiles, Devices, Languages and regions, Provider connection, Integrations, Activity log, Data and history), each says once whose its settings are, and the search still finds them by their old names.
- In Settings, Subtitle background can be chosen beside Subtitle size, settings that depend on another stand under it, revoking an API key asks first, and resetting the channel watch time has Undo.
- The web app's pages, player and dialogs speak plain English: "stream" and "provider connection", "Saved on server", "Activity", "device", "Dark" and "Light", full names for each button. A button that takes a reminder or a recording away says so.
- A channel or a game without listings plays, opens again and again, and says "No program information". A page that cannot be drawn shows one message with a way to Home.
- Escape closes the sheet on top also while you are typing in one of its fields.
- Name and number of a channel are saved at once, like the rest of that sheet.
- A name or number typed in Edit channel is saved however the sheet closes: Escape, Back and the close button too.
- Words that did not match what happens are put right: the channel number hint (the two channels usually swap), "Record even if someone is watching" and its recording menu ("Let viewers keep watching"), the data rates under
  Video quality and in the player, what a restore replaces, what OpenSubtitles receives, when the recording times apply to games, and whose limit of one stream it is ("Tallylamp plays one stream from your provider at a time.").
- Two preferences saved at the same moment are both kept.
- A menu no longer opens with a stray line above its first item, such as the one of a scheduled recording.
- In TV mode favorite channels no longer lie over each other, the arrows reach "Select all" in Channels and the settings search from every section, and a press between the two lines of Home's title opens the title. The list of places in the Library keeps to its own column.
- Episodes on the Saved on server wall say which they are, and can be filtered.
- Subtitles stand above the player's controls, the title of a new channel and the next-episode card, measured as they are.
- The live bar reads left to right: where the buffer begins, the time on the knob when you are behind, and live at the right end.
- In the web app a preference is saved in the order it was chosen, the newest choice wins, and it is not lost when the page is reloaded or another profile is chosen right after the press. A change the server refuses goes back and says why.
- The web app's text has one set of sizes on a computer, a phone and in TV mode, where it now matches the TV app. Nothing is set under 13 px, small text is no longer narrowed, links inside sentences are underlined, a button that cannot be pressed yet steps back, settings stand in one kind of row with the control beside the name (below it on a phone), and everything pressed with a finger is at least 44 px high.
- Web: when something stops what plays while you are on another page (the sleep timer, somebody else), a channel or film that was still opening is given up too. The server could open it all the same and hold the line for it for half a minute or more.
- Who is watching is up to date at once, in the web app and in the TV app: the server now says when a screen joins what is already on, leaves it or goes on to something else.
- "Replace everything" counts at once. The recordings and series of the file are there without a restart, recording padding and the other settings are the file's, and nothing of the household before is written over them. What plays ends, a press that is still being answered (somebody is being asked to switch) starts nothing afterwards, and a
  file is refused, with a sentence, while something is being recorded. A browser that goes away while the file is being brought in changes nothing about that. What was recorded of a recording that
  the file does not have is put aside in `media/keep/aside`, not deleted, and a folder that can't be moved stops neither the file nor the next start of the server. A file that is refused no longer counts against what is being fetched from
  the archive, which gave up after six of them.
- A part of the app that a blink of the network drops is asked for once more. The search could stay blank, a button (the lamp, a menu) could do nothing until the page was reloaded, and the sign-in page could stay white. What does not come the second time either is said, with a way to load it again.
- A screen's log or the subtitles the house keeps for a film are given up after 15 seconds when they do not arrive. The log's sheet could say "Reading it..." for as long as the page was open.
- The web player no longer breaks on a channel that has no listings (a team's channel, a game): the controls stopped answering.
- On a phone the search page is no wider than the screen, and the words of the card that shows while a channel opens are at least 13 px, as are the smallest subtitles. Small drawn covers no longer set words too small to read.
- TV mode switched on from a phone keeps words at their usual size, and Settings puts its list over the settings there. The words were a few pixels high and the settings a letter wide, so the switch to turn it off again could not be read.
- With a TV remote, the buttons above a page of the Library (Record a series, Schedule a recording, Clear history) can be reached from the list under them.
- A robot walks the web app in the browser tests: every page on a desk, a phone and a TV, and presses at random with a seed. CI runs the browser tests.
- What the server refused is now said and nothing closes over it: renaming a screen or a list, recording by time, merging two movies, "Lock again now", signing a screen out, taking a gone program off the watchlist, and Trakt, online services, program keys and subtitles that did not load.
- Every result of "Find a setting" now opens its page, shows the setting and puts the focus on it, also on a TV and while the page is already open. Eight settings are found by their own names again ("24-hour clock", "Still watching?"), and a child is no longer offered ones only a grown-up has.
- Everything the server says is in plain US English, in the same words as the apps: the provider connection and streams instead of "the line", your server and the household instead of "the house", versions and feeds instead of copies, devices,
  adults and children. The sheets that ask before something is stopped, the lamp, recordings, errors and notifications say what happens and what to do. A test keeps the old words from coming back.
- Times in the server's sentences say AM or PM, or follow your 24-hour clock, in the household's time zone: recording questions and notifications (each person by their own clock), "Stopped at 7:20 PM", overlaps and what comes back later.
  Lengths read "46 minutes" and "1 hour 46 minutes".
- Fixed: a live event without a schedule opened twice could break the web player, because the server sent an empty list as nothing. Every list in every answer is now a list.
- Settings, About names the skip keys with your own seconds, as the list of keys over the player already did.
- Who else is watching is shown as a list; its rows no longer look like something to press.
- The web app no longer offers "Show scores" in Settings: nothing ever read it, and the listings carry no scores. The server still takes and gives the field, so that older apps go on working.
- "In the house" reads again what the other screens play when it is opened and while it is open. A screen that had joined what was already on could stand there as "Nothing on", with no way to stop it.
- A screen that agrees to give way to a recording now goes on with that channel. It could stop on the card that says its picture was taken, while the line stayed held for the new one.
- The TV app's Events page shows the games of the part that is chosen, also when that part was open before. "Your teams" without a team has an OK, so the ring is never gone.
- In the TV app a program that is still on and comes from the provider's archive ("Start over") says how far behind now it is, Live leads to live, and where the archive ends it goes on live by itself instead of standing still for a
  minute. Rewind in the first seconds of a channel stays on what is there, because no archive has that part yet (`LiveInfo.now`). The web app no longer calls such a program live either.
- In the TV app a channel that does not come is one among others: Up, Down, the list, the digits and the previous channel work from there, it is tried again by itself, and Back opens the guide at it. A channel that the provider drops says
  so for as long as it is so, plays nothing twice, and comes back by itself (`Stopped.lost`).
- In the TV app the previous channel is right also after a look at the next one and back, the recent channel under the ring stays there while a picture comes, and from a game the arrows and the lists go on from the last channel. In a group
  of thousands the arrows go through that group, also held.
- The guide of the TV app opens with the channel in the middle, so that no key to the side moves the rows, and the channels of a group are in sight while somebody goes through the groups. In the menu OK on the page one is on leads
  back to it, and Back closes the menu and nothing else.
- In the TV app Back from a movie leaves it waiting on its page, with its place, and never leads into it again: where nothing is left to go back to, television is on.
- In the TV app the group for Up and Down belongs to the person. A child changes what goes with them and not how the TV works for everybody. Settings name what people look for: auto frame rate, passthrough, buffer, audio delay, software
  decoder.
- Fixed in the TV app: the question who is watching could be walked past by the guide, search and play keys, a reminder, a phone and another app; another app could change the channel, or end this one; the lock on the settings was open
  without a network, and for a child after a grown-up; the line stayed taken after the app had opened with Home, or was left and opened within a second; what was taken away with Undo came back when the app was left; an update hung
  after Home at the box's question; a full disk ended the app; and two of one name in an answer did.
- The TV app no longer ends by itself on a title whose page has a shelf of more with the same actor, or wherever the house, a guide or the provider names something twice.
- What somebody is in the middle of is on the home screen of the TV box too, among the entries of its other apps in "Watch Next", with its place: movies, shows with their next episode, recordings. Below it the app has a row of
  its own for whoever is watching on that screen: games, programs and channels that are on now and until when, recordings nobody has watched, picks with their reason, the watchlist, and what is new. A press plays or opens it at once,
  and Back leads to the app's Home. Where the app asks who is watching at every start or for a PIN before it opens there is nothing, nor for a screen that is signed out, and nothing that is for adults, hidden or locked, or was watched privately, is ever there. Each of the two has a switch
  (Settings, This TV), and what is taken off in the launcher stays off until somebody watches on.
- The TV app has everything over the full picture: a banner that names the next channel with the press, OK for the recent channels, a line of time with programs as its parts, live and "4:18 behind", round buttons in an order one can choose, and
  sheets for subtitles, sound, shape, versions, speed, the sleep timer, recording and other screens. A held key runs through the channels, or along the line, and tunes or goes there once, when it is let go. The question of another
  person, the sleep timer and the next episode lie in a corner and take no key that was meant for something else. Held Down is no search any more, because Down had to wait for the finger to know which it was.
- The TV app has its guide: seven rows by three hours with what is on in color, the details of the program in focus, the picture going on in its window, groups with a menu left of them, reminders and recordings marked, and
  what is over played by going back a day. OK plays in the window and again on the whole screen, held it opens a menu for the program, the channel and the group. Favorites, own lists and what is hidden are changed for many channels at
  once, lists are sorted by group, and the arrows go through them in that order. It opens from a copy on the box before the network has answered, and thousands of channels cost it no more than a few.
- The TV app has the channel list over the picture: Left opens it on the channel that is on, Left again the groups, Right the channel's programs over all its days. It can stay open, stand beside a smaller picture, and leave by itself. The
  whole guide can lie over the picture too.
- In the TV app holding Back in the guide goes to the full screen, and holding Left in the groups to the first of them.
- The TV app has Home, Movies, Shows, Events, title pages, Search and My list. Home leads with one thing and keeps still while somebody goes through its rows; holding OK on anything plays, keeps, marks, records, reminds, or says "more like this" or
  "not for me", and what takes something away has Undo one press down. Everything there is stands on one wall, however long, narrowed by genre, years, rating, language and what is in the file, with a dial at its edge. A title's page has its
  copies, its episodes by season with marks up to any of them, who is in it and when it is on TV; Events is a board by hour with a person's teams in front; Search goes by voice or by letters and keeps its answers in their order; My list has what is
  kept and the history by day. The picture goes on small on every one of them ([android/app/README.md](android/app/README.md)).
- Search also finds what is over and can still be played ("From the archive"), as far back as its channel keeps it and a week at most, in the browser and on the TV. Pressing it plays that showing from its start.
- In the TV app a thing has one menu wherever it is met: a program or a channel offers the same on Home, in a search and over the picture as in the guide, in the same words, with a way from there to where it stands in the guide. A
  recording, a reminder or a star that is made or taken back in one place is so in all of them with the press. A program from the past can be kept as a recording, Next and Previous go from episode to episode, and what asks something in the
  corner (another person, a reminder) is reached the same way each time and never takes a key that was meant for something else.
- Recording a program that was recorded and stopped before goes on with the rest of it. Until now the part that was there was the answer, and nothing ran.
- The TV app has its recordings: what runs, what is to come and what stands in its way, shows with their rule, single ones and missed ones with the reason. OK plays, also from the start of what is still being recorded. A time of one's own, once or
  on chosen days, a show by its name, changing, stopping, keeping and deleting several at once are all done with the remote, and what goes away can be taken back for six seconds.
- The TV app reminds: a card over what plays, over another app where the box allows that, and out of sleep when somebody wants it. It can change the channel by itself as the program begins, never when that would stop somebody else.
- The TV app has its settings, beside the running picture: every choice that something reads, languages in the order of one's liking, margins with four corners to look at, another TV to take after, people with PINs and children, a lock on
  the settings, and for grown-ups the line, the lists, the guides, the disk, the screens and the backup in a line each, with a code for a phone where more is to be done.
- What each key of the remote does can be chosen, pressed and held apart, by pressing the key one means, also one nobody has a name for. A change that would leave somebody without a way back is not taken.
- The TV app comes to the front when the box starts or wakes up, if somebody wants that and the box allows it. No accessibility service is needed.
- `Recording` says how many minutes early it begins and how long it runs over, and a change that leaves these out leaves them as they are. Turning "whoever is watching" on in the web app no longer takes them away.
- An hour can be recorded by the clock, again and again: on chosen nights from a time on for so many minutes, whatever the guide has there (`SeriesRule.minutes`).
- A PIN that an app sends is checked also when nobody asked for one, so that a TV can ask for it at its start and before its settings.
- The TV app can be put on a box and watched with: it finds the house on the network, is let in by a phone, asks who is watching, and comes up on the last channel, full screen. Up and Down zap, Back shows the guide's page with the picture small,
  and leaving, sleep and a lost network do what the tuner promises. Its look, its keys, the pieces its pages are made of and a hundred settings are there; the settings of a TV are kept by the house, and what two people change at once is put
  together. Most pages are still empty ([android/app/README.md](android/app/README.md)).
- The TV app updates itself from the house: it offers the newer version, checks what it fetched against the hash, and the box asks once before it is put in.
- A place is kept that a screen could not tell when it was there: a film that played on from memory while the server was away, or was started again, goes on where it really was, and not where the server last heard of it
  (`Beat.late`). A pause that is told after more than a day no longer takes the place from what was watched elsewhere in between, and a beat that is held up no longer keeps the next session of the same screen from saving.
- The TV app loses no place to a crash, a cut of the power, a lost network, sleep or another person on the same screen: what the house has not heard is written down on the box, for each person, and told before the title is asked for again.
  A pause while the house is away holds when it comes back, a question stays open whatever becomes of the picture under it, and the channel of yesterday comes back also when the provider had a hiccup.
- The TV app has its core: signing in with a code, the client and its event stream, and the state machine from a key on the remote to the last word to the server, which keeps places, gives the line back when the app is
  left, comes back by itself after a lost network, and never takes a busy line for an empty room. No screens yet ([android/README.md](android/README.md)).
- The contract with the server is also there in Kotlin, for the TV app: `make types` writes both languages from the same Go files, `make quick` fails when that was forgotten, and what the server really answers is kept as golden
  files that the Go tests write and compare and the Kotlin tests read.
- Fixed: behind Dispatcharr, a movie now plays its own file. Where Dispatcharr had put two under one entry, pressing Play could start the other one, such as another movie of a different length. Movie lengths are looked up once more after this update, and a movie that was already in the house is fetched once more when it is next played.
- Fixed: pressing Play on a movie no longer starts another movie that is listed under its name, or a cut-off piece of it, where the running times give it away. A version that runs far longer or shorter than the movie never starts by itself; when nothing else is there in your language you are asked first, and "Play it anyway" plays it. A child is not offered it: they are told that an adult can play it. The movie's page says how long the movie runs, and the list of versions says which one does not fit. A place from a version of another length is not gone on from; each keeps its own, so nothing half watched is lost.
- A second table from Wikidata comes with the server: how long films run, by name and year, so that another film listed under a film's name can be told by its length.
- A copy in SD no longer comes before a sharper one in the same language because the sharper one has to be converted for a phone or a computer, unless saving data is chosen. Copies in 720p and up still play as they are.
- A rating the guide gives only after a recording is over counts too: a child no longer gets a recording that turns out, also in the minutes in front or behind, to hold what is for grown-ups.
- A recording is held to what the guide already says as soon as any of it can be played, also one kept after the fact, and not only from the next guide on.
- A second picture that is being converted stops also when the first one shows only after a while that it has to be converted as well.
- What is offered again from the disk plays: a beginning that is up to a minute short is played from where it is, where before the press answered that the part isn't here any more.
- Trakt: what it answers that it does not know is no longer taken for sent. It is told again once a day for seven days while everything else goes on, and the Trakt page says how many there are.
- Trakt: what it has already no longer waits to be sent because an answer about something else can't be read.
- Trakt: connecting another account no longer hands it what waited for the one before, or that one's choices. Turning the watchlist on while Trakt is being read brings it in at once.
- Somebody with no language chosen can open Home, the Movies and Shows pages and upload subtitles again.
- A subtitle offer older than 30 minutes asks for a new search.
- What a screen watched privately is not named afterwards in the house log or the list of what can stand beside, also after a reconnect; the sheet about it says no kind.
- A child gets nothing from a channel's grown-up hours, on their own page or in another app, also not by the number of a piece, and a recording that is hidden from a child is not played to them by its number.
- Whoever picked one feed of a channel by hand still sees the others to change to.
- The web app's first script is smaller (75.0 to 73.2 KB): menus, tooltips and what later pages change load after Home.
- A film another app reads over one request neither stalls nor loses its address while it is read, and a channel a PIN opened stays open there when the PIN's time is over.
- After going on into the next stretch of the archive the picture is the screen's own again, changing the small picture leaves the big one alone, and nothing that has not been on is offered as next.
- "Goes on" is now "Deleted on" (recordings) and "Leaves the list" (saved programs), the search calls what has been on "Earlier" and says when it ended, and History on a phone keeps "Watch it again".
- A screen can have up to four pictures at once: a recording or a movie that is in the house, an earlier hour of a channel, or a channel somebody else has on, beside what plays. Only one of them brings anything in, and a second picture never takes the line from anybody; what would need it says so. The player has a second picture in a corner.
- Watching privately, for one press or until it is turned off on that screen: no place, history, last channel or picks, nothing told to Trakt and no subtitles looked for by themselves, and others read only that something is on. Not for kids.
- Another app on the box, such as VLC, can be given an address to play: complete, without a sign-in, alive while it is fetched.
- "Still watching?" can be asked after 15 or 30 minutes too, and is asked once for a screen.
- Catch-up goes on by itself into the next stretch, up to live, and back into the one before.
- A child gets no recording that is rated above them: the age a recording keeps did not count where recordings were listed or played. One made by the clock takes the age of the strictest program the guide lists in its hour.
- A screen hears once when the disk is so full that live TV can't be wound back as far as usual; Settings says it with the storage.
- A program can be saved for later on the watchlist, from its sheet in the guide or from the search. The list says whether it is on, to come, recorded, or for how long the archive still has it, and a program that nothing can play any more
  leaves by itself after a week. A whole kind of the list can be emptied at once, with Undo (`PUT /api/watchlist/{channel}@{start}`, `DELETE /api/watchlist?kind=`).
- The history can leave out what can no longer be played, as a choice of each person, and offers to watch again what a channel showed where the archive or a recording still has it.
- Single recordings can go by themselves after a number of days, chosen for one or for the house; never unless somebody chooses it, never an episode of a series, one marked to keep or one somebody is in the middle of. The days count from the choice
  at the earliest, and the list says when each goes.
- A time can be recorded again and again: a channel, nights, a start and a length, whatever is on then (`SeriesRule.minutes`).
- The app on a screen can leave its log with the house. Addresses and logins are taken out as it arrives; grown-ups read, download and delete it under Screens. It is sent nowhere.
- Settings say how many connections the subscription allows, by the provider's own login.
- The search has a group of what has been on and can still be played, and lists all channels, movies or shows that match, a page at a time.
- A reminder keeps its own key when a channel's key changes: two reminders on one channel could become one when the lists were read.
- A recording that is in the history has its name there.
- Subtitles of the house: a film or an episode takes a .srt, .vtt, .ass or .ssa file in any common encoding, from a phone or a computer (a TV names the page to open there), and every screen offers it like the ones
  that came with it, at a timing somebody can set. With the house's own OpenSubtitles key they are searched from the title or the player and fetched once; "Fetch in my language when there is none" is off until a grown-up
  turns it on.
- Trakt: each grown-up can connect their own account by a code. Films and episodes they finish are added there, never twice and also after Trakt was away; what they watched elsewhere is ticked here without ever
  unticking, and their watchlist can come in. Never channels, games, titles for adults or anything of a child's profile.
- A household can change its channels: another name (emoji too), a number of its own, another channel's logo, a picture from an address or none, and listings moved by minutes. Everything is laid over what the provider lists, by the
  channel and not by its place, so it holds through every new list and is one press from the original. Where the provider makes one channel of two, what was changed about either stays. A number that another channel had says what became of that one, also where the provider has one number twice. A change that is refused has changed nothing. `PUT /api/channels/{key}` takes any part of it, `POST /api/channels/edit` does it for
  many at once, and Settings has a page for it.
- Groups for everybody in the house, with their channels in an order of their own. The provider's groups can be renamed one by one or by a rule that takes "USA |" and the like off all of them, with a preview, and stand in our order, by name, as the
  provider has them, or by hand. A name or a lock stays on a provider's group that is called something else tomorrow, and Settings lists the ones the provider no longer has. Each person can order the groups they see, hide built-in ones and genres of movies and shows, and sort every list their way, also by hand, with favorites first if they like.
- Channels and groups can be locked. On shared and kids' screens they then need a grown-up's PIN to play and to read what is on, for as long as the screen says: that once, 10 minutes to 2 hours, or until the app starts again. A screen can also ask for
  the PIN before it opens, and at its settings. What was opened goes on when the time of the PIN is over, a jump back and a reconnect included. A lock holds while the provider leaves the channel out, for what was recorded, watched and logged of it, and for every part
  of a channel that becomes several. Whatever would open one another way asks for the PIN too: a child's profile made a grown-up's, a new grown-up, deleting what was recorded there. What stands in the way of a recording, and the question about one that is due, have no name where they are locked.
- An app that is refused something locked is told what to type the PIN for (`key` in the error), and the same request then goes through.
- Favorites and hidden groups can be brought along from another app as a list of names or numbers, an M3U playlist or JSON. What a name could mean is shown for a choice, a number that says another channel than the name counts as that, and nothing is saved before.
- The guide has "Recently watched", can list the channels without listings, sort by number, and start the count of what is watched over. Channels can have the provider's numbers instead of ours.
- All of this is in the export. An export from before does not take it away, how people sorted their lists included.
- A screen can ask where a channel is in a list of the guide (`GET /api/guide/place`, by key or by number), to jump there in a list of thousands without reading up to it.
- The guide no longer shows a channel twice and leaves another out when the list changes while it is scrolled, as when it is sorted by most watched and something is saved on a phone: the answer's `version` now changes with the list, and the screen reads it again.
- A provider login that is set only in part (`TALLYLAMP_PROVIDER_*`) no longer keeps the server from connecting. The log says which setting is missing.
- "Still watching?" is now also asked in a row of episodes that play by themselves: the next one no longer starts the count again.
- "Still watching?" can be asked after 1 to 8 hours or never, chosen by each person ("Still watching?" in Settings) or for one screen (Settings, This screen). It stays at 4 hours until somebody chooses.
- Grown-ups see when the subscription ends and hear of it two weeks and three days before. The date is the provider's own: behind Dispatcharr that needs the provider's login, since Dispatcharr itself always says 90 days from now.
- The house can give its TV app: a `tallylamp.apk` copied into the app folder is offered to every screen with its version and hash, at `/api/app/tallylamp.apk`. The start answer says the level of the API and the oldest app build it serves.
- The server keeps the channels each screen watched, and "Open on the last channel" now does what it says: the app opens on it when the line is free or already showing it.
- A screen can take a whole list with its listings in one answer (`/api/guide/sync`), up to 48 hours, to keep a copy of the guide on the box. It costs nothing while the copy is current.
- The guide has "All channels", every channel of the house in number order, with a person's languages and hidden channels respected and a way to see everything (`all=1`). Lists can be put in order by name, by the provider's order, by when a channel was added, or by what a person watches (`sort=`). Paging stays fast with 10,000 channels, and each person's lists are worked out once per reading of the lists.
- What a person hid can be listed (`GET /api/hidden`), channels and groups with their names, so that any app can bring a hidden group back.
- A screen keeps its own settings on the server (`/api/screens/{id}/config`): an app's keys and player settings survive another person, a sign-out and a new box, can be copied from one screen to another, and go into the export.
- A screen can always come first, such as the TV of the living room with our app on it: a grown-up says so in Settings under Screens, or while letting it in. What somebody plays there starts at once and without a sheet. Whoever had the line
  keeps their place, reads who has it now, and can watch along or, as a grown-up, take it back in two presses. An ordinary recording gives way and is completed from the archive; a must-have one is the one thing the screen is asked about.
  Others can join, ask (20 s, it keeps by default), or take the line with a grown-up's two presses, which then holds until the program is over, with who waits and "Give it back" as for a TV app. Of two such screens the newest press wins.
- A screen that goes on by itself, after sleep or a restart, never takes a line that is in use: it is shown who has it (`PlayRequest.again`).
- Our app and another one on the same TV: going from one to the other asks nothing, and the other app still gets the line whenever it wants it.
- A confirmation to stop somebody is no longer good for a screen that is getting the line in that very moment.
- Of several feeds of a channel a TV is no longer given a smaller one first because the better one is in MPEG-2 or in 10 bits: what the TV decodes counts as played.
- "Yes" to "Still watching?" counts as a press on a screen that always comes first and had gone on by itself: from then on it comes first again.
- A recording of a channel that comes in several languages says so in the browser, as the channel does, instead of "This copy has one language".
- A TV app that opens video files by itself now gets a movie or episode as the file it is, MKV, MP4, AVI or MPEG-TS, with every sound and subtitle track in it (DTS, Dolby TrueHD and picture subtitles
  included), when it can play the picture and a sound in your language. It says what it can do with the new words `mkv`, `dts`, `truehd`, `pictures`, `mp2`, `interlaced`, `avc10` and `codecs`, which hold for channels as well; browsers play as before. Dolby Vision
  profile 7 is repackaged without its Dolby Vision marks for a screen that has none. A file that the app's own reader would open without a picture or without
  the sound, or refuse to open (compressed subtitle tracks, old codec names, some AVI and disc streams), is repackaged or converted as before instead.
- Dolby Atmos carried in Dolby Digital Plus is now labelled as such when a channel or a movie is repackaged, so that a player that hands it to a receiver can name it.
- A channel is written as it comes: 1080i, MPEG-2 and 10 bit pictures, every sound track, subtitles as pictures, teletext, and what the sender says about them. A screen with a player of its own (`Caps.ts`) gets exactly that, and
  picks its language itself. For a browser the picture is made anew only when it needs that, for that browser alone: 1080i at 50 or 60 pictures a second as before, and nothing is converted while only a TV watches. Recordings
  and reels from before play on.
- For a screen that takes the stream as it comes the first piece of a channel is half as long, so its picture is there 0.15 s earlier; one in 1080i, a second earlier. A picture that has to be made for a browser is there a fifth to a third sooner
  than before, and does not stand still while the next one is made.
- A screen that jumps to another part of a channel, or leaves it, no longer interrupts somebody else whose picture is being converted: in a recording, in the past of the channel, or beside it.
- However many parts of a channel are asked for at once, only as many are converted at the same time as the machine can do. The others wait their turn, first those of the screen that would stand still first, and a
  part that is not ready after 9 s is answered with `not_ready` and `Retry-After`.
- Whoever listens to another language on a channel hears the main sound while the station does not send that track, instead of nothing, and the other language again when it is back, without a break in the picture, whatever the picture
  is like. `BeatReply.sound` says which one is heard.
- A channel whose sender is broken can no longer fill the memory: everything that waits for its picture has a bound in bytes. What is left out is counted in the log.
- A recording or a rewind that begins in the first moments after a channel came on, between two key pictures, no longer stays dark in a browser.
- When a screen could not show a channel, the channel was converted for everybody from then on. Now it is converted for that screen, and its sound too, whatever it is: a screen cannot tell which of the two failed.
- `Session.audio` and `comes.audio` name all sound tracks of a channel with their language, channels and whom they are for, `comes.text` the subtitles, teletext and caption services, and `rate` how many pictures a second
  really reach the screen: 59.94 for 1080i, not 29.97.
- A channel whose clock began anew in the very first picture of a segment lost two pictures there when it was converted.
- Where a station sends Dolby sound without saying more about it and AAC in another language, the station's own language is played.
- The TV app has the logic of its guide, remote keys and display mode matching: the guide keeps reaching ahead and moving with the clock while it is left open for days (nothing to see yet).
- The TV app has its player. The old picture runs on until the new channel is there, captions and picture subtitles show, Dolby and DTS go to the receiver untouched when it takes them, sound and subtitles can be shifted, the screen
  can take over a film's rate and has its own again for what follows, and films play as files with all their tracks. When a decoder dies or the receiver goes away for a moment it goes on where it was, with the sound, the
  subtitles and the speed somebody picked. A pause said to the box, or another app that takes the sound, counts like a press on the remote. A picture of another shape comes together with its frame. A probe, in builds for testing only, measures a real box: channel changes, screen modes, decoders, and how a guide of 9,000 rows scrolls
  ([android/player/README.md](android/player/README.md)).
- Where a file does not say which language is spoken, the house now listens. At night, when nobody watches, it takes half a minute of sound at two places of such a movie or show (at four before it says that nobody here can follow it,
  80 titles at most a night) and looks for subtitles burned into the picture. The title page says how it is known: "Korean, by the sound of it, with English subtitles in the picture". What is spoken in a
  language of yours plays as heard, what has no sound or subtitles you can follow leaves the lists, and what it cannot tell stays as before. Only English words can be read in the picture.
- The container image brings what that takes, whisper.cpp with the Whisper base model (about 60 MB) and tesseract. It needs a processor with AVX2 or a 64-bit ARM one; where it cannot listen, Settings says why.
- The bar of what is loaded no longer trips when a part of it goes while it is read, which showed as an error in the browser's console.
- Home has a row of what is on TV for each person, "On for you tonight" (by day "today"): films, shows and games that are on or start in the next hours, each with the reason it is there ("You watch this", "Like Survivor", "Your team",
  "On your watchlist"). A film that began a while ago is offered only where it can be started over from the catch-up or from a reel that is still running, and says so. A film, or an episode, that leads the page or waits in Continue watching is
  not repeated there. Cards stay while somebody looks, until they are over. Somebody the house knows nothing about does not get the row; `Prefs.homeRows` moves it or takes it away (`on-for-you`).
- The row of games on Home is called "Games tonight". A game that stands in "On for you" is not in it a second time.
- Home asks again when a program or a game on it begins, not only when one ends. A program whose hour has come can be watched from its card before the answer is there.
- A show the guide dates from before the library's show began is taken for another show of that name, on Home, on title pages and in program details.
- When a card that has focus goes from a shelf, the one beside it takes the focus.
- Search suggests a followed team's game also when it stands in "On for you".
- The routes only settings, first run and title pages ask load with those, which leaves room in the first script.

## [0.1.0] - 2026-12-25

The first release, under the MIT License.

- Home has a shelf of picks for each person, made from what they watched, saved and said, each with the title it is like. A second shelf goes by something they saved, another one every day. With little to
  go by it asks "What do you like?".
- "More like this" and "Not for me" in the menu of a movie or show and on its page. The second takes it off the shelves, and some of what is like it, with Undo. "What you like" in Settings shows what the picks go by, takes things
  back, and leaves out whole genres.
- "Because you saved" goes by what a title is about, not by the shelf the provider put it on.
- New, 4K and genre shelves lean toward what a person likes, and are no longer half full of titles made in languages they do not speak: a tenth, or as much as they watch of them.
- A provider calls much "English" that was made elsewhere. The house now knows from Wikidata in which language a title was made, and from the files what is spoken and written in them. What has neither sound nor subtitles
  in your languages leaves the lists and the search; what may have none leaves the shelves only. What you saved or watched stays, a wall says how many it leaves out, with "Show them", and "What lists show" in Settings changes it.
- At night, from one to seven, when nobody watches, the house looks into foreign movies and shows that do not say what they have: a few seconds each, 400 a night, the least important use of the line.
- A card says "Korean" when that is what is spoken in it, and a title's page whether it is dubbed or has subtitles. A language by its name on the wall also has what was made in it.
- Channels in other languages (Telemundo, ICI Télé and the like) leave the lineup, the genres and the countries for a list of their own, "Other languages" in the guide. Favorites, your lists and the provider's groups keep them.
- The search counted what it holds back twice when it had to try a word again. A title page no longer breaks when its cast names somebody twice.
- The first page after a restart no longer fails when nothing had been saved since.
- Channels keep surround sound: Dolby goes untouched to a screen that plays it, as 5.1 to one with the loudspeakers or somebody who always wants it (a new choice in Settings), and as a stereo mix with
  clear voices elsewhere. Commercials in stereo between programs in 5.1 no longer stop the player.
- Of a channel that sends stereo and Dolby 5.1 side by side the second is kept.
- HDR and HEVC channels go untouched to a screen that shows them; for others the picture is fitted to an ordinary screen, smaller when the server is slow, or another feed is tried and the reason said.
- The Quality sheet and the facts panel say what a channel really sends and what this screen gets of it.
- A source that starts over in the middle of a packet of sound no longer leaves a click: the whole packet takes its place when it is sent again.
- The time that is proposed for recording a show is that of its new episodes at any hour. Late at night it could be that of the repeat.
- "Save data" holds for channels too: 720p at about 3 Mbps. A server that is too slow to make a 4K channel smaller sends it whole to a screen that shows it.
- A feed with surround sound or HDR comes first among equals where the screen has use for it. Subtitles that a channel sends as pictures are named.
- A screen that is stopped or changes the channel while its playlist request waits gets the end of the list instead of an error.
- The stereo mix of films and channels keeps voices as loud as the sides also with ffmpeg 8, which follows the sender's quieter proposal.
- A small file can no longer claim gigabytes of memory: the index of an MP4, the header and packed blocks of an MKV and every piece cut from a movie have limits, and of a dozen languages only
  the one that plays is unfolded. A movie of four hours with eight languages needs a quarter of the memory it did.
- A movie never fills the disk: it stops 1.5 GB before, says so on the screen, and goes on when there is room. One that is larger than what is free comes in as it is watched, and no other movie is
  deleted for one that would not fit even then.
- A provider can no longer send the server to a device in the house: redirects are followed to public servers and from the engine to itself only, and an address that was public
  when it was typed is not followed into the house later. A proxy set in the environment is not used any more.
- A provider's list without an end, with one endless value in it, or larger than the server has memory for, is refused with a sentence, and the lists that were there stay. The provider's guide has the same limits as added ones.
- A program guide has one limit for the memory of everything in it, not only for its descriptions, and programs that have passed no longer keep the whole guide in memory that they were read with.
- A line that was taken from the TV: the house says when the TV waits for it, read from Dispatcharr's own log, gives it back with one press, and asks whoever holds it when their program is over. Stopping
  the TV takes two presses.
- The house password can be changed in Settings, with the other screens signed out or not, and a forgotten one is replaced with `tallylamp password` on the server.
- Signing the other screens out with a new password also takes back the keys of other programs, and says so.
- House log for grown-ups: 30 days of who watched what and how it ended, with channels that were only passed folded together, and a button to clear it. Kids are "Kids" in it.
- Sentences name people, screens and TVs as somebody would say them, for one, two or three viewers, and never tell a child what a grown-up put on.
- Wrong PINs lock a profile only on the screen where they were typed.
- When another person takes a screen, what was playing there ends, with its place kept.
- New screens don't bring new tries at a PIN: all the screens where it was never right share ten, over sign-outs and restarts. The screens where it was right go on working.
- Somebody who said no is not asked again for five minutes. A kid books three recordings at most, and can't sign a screen out or turn its messages off.
- A child who is refused gets a sheet with something to press and lands where they came from. A screen that was stopped does not start over when its page is loaded again.
- One guest can't hold every pairing code: the address with most of them makes room for a new one.
- A new TV app is asked about once and named; a phone says over Home what the line is doing; channel tiles lost their numbers; a title's button says "Playing" while it plays.
- A recording that needs the line from another app also asks grown-ups on closed screens.
- What a shared screen missed while a grown-up used it is not told to the child who takes it next.
- A kid's screen gets no picture of a title that is not for them, and the log names a proxy that is missing from the trusted ones.
- A movie or an episode that the server behind it has under another number by now is found again by its name and plays, the very copy that was asked for. The movie lists are read again
  for it when nobody watches, and what is kept about a copy (what is in it, that it was chosen, what is on the disk) goes along to its new number.
- A show that is gone is not taken for another one of the same name: the year has to agree, and it can't be one that is in the lists already.
- When a copy gives no picture, only copies in a language the person understands play in its place. When there is none left the sheet says so and offers the others by their language, one press away.
  A copy that failed a moment ago no longer makes room for one in another language, and "Try again" stays in the language somebody started in, also when none of the copies is in theirs.
- A copy whose label promises a language that its own header doesn't have is put down before anybody hears it, and the next one is tried. When there is none, a sheet says what it is in and plays it all the same if they like.
- Copies: one that is labelled English and speaks French says "Labelled English" under French, and comes after every copy whose language fits or isn't given.
  Why the first one is the first is true of that copy: one in another language, or without one, is not said to be in a language the person understands, and what is only labelled or likely says so.
- The lamp never says "Bringing in" with nothing after it: an episode that comes in for later is called by its show, and what cannot be named is "a movie" or "an episode".
- Settings, Connection says where the details of the files come from: straight from the provider, or one copy per movie, and which variables change that. With the provider's own login it goes by what the
  provider answers: "The provider refused this login" says what to correct. A login that was refused is not tried again for every copy.
- The synthetic provider can give the copies of a movie or a show other numbers, and answers Dispatcharr's search by name.
- Series: a show is recorded by its nights, about its hour, new episodes only, or whenever the guide names somebody, also one that is not on today. Repeats are told
  apart by number, date, name and description, and whatever is left out says why. Episodes stay for good, the last few, or until some days after everybody has seen them.
- Recordings of a show stand together with a page of their own, begin where the program does, and lead from one episode to the next.
- What a recording misses, because the TV took the line, the provider broke off or the server was down, is fetched from the channel's archive.
- The synthetic provider has a nightly talk show with changing hosts and unmarked repeats, and a control that changes its guide.
- Program guides beside the provider's: free public ones by country with one press, or any XMLTV address. Channels find theirs by call sign, name or
  team, checked against what the provider lists for the same hours, and a person can correct it on the channel's page. Tomorrow night is filled in.
- The guide says more: episode numbers, new and live, ratings, the year or first showing, pictures, and each program's own color.
- Games on ordinary channels are on the Events page, joined with the slots that show the same game.
- The provider's guide is read again well before its last listing ends, however short it is.
- Kids: a kids' channel closes for a kid while what is on is rated above their limit or is a cartoon for grown-ups, also in the middle of watching,
  and such programs show only their hour.
- Signing out clears everything in the browser that names a title, pictures too, and a screen that was removed does it by itself and asks for the password. When somebody else
  takes a screen, the pages kept for the one before go.
- Opening the app again shows the whole of Home from what was here last time, in one drawing and with one question to the server; who has the line is never shown from an old answer.
  It takes half the time on a desktop and a phone, a third or less on a television.
- The guide opens with one drawing instead of three, and scrolls along the hours without writing to the page; an answer that arrives draws only the rows it is for.
- The player library loads while the server finds the picture, not after.
- Subtitles from an `.srt` or `.vtt` file on this screen, for films that came without words.
- A copy that somebody picked in another language is never swapped for one in their own without asking. A recording that misses something says how much of it there is, and one that is cut right after it began says so at once.
- What is going to be recorded next is on the first page of the Library. Escape in the channel list over the picture empties the filter, then closes the list; Enter in search plays the best of the one kind that is chosen.
- A star on every channel tile, chips for one kind of answer in search, and the mini player's buttons on the picture beside the guide.
- `web/scripts/speed.mjs` measures reopening, the guide and the shelves, one build against another.
- Architecture, design, line rules, speed budgets and the API contract.
- Curation: provider rows become channels with variants, local stations by market, events with every slot that carries them, and
  films and shows with their copies. The rules are data in `internal/curate/rules`; keys and channel numbers survive renames.
- Search: one index over channels, the guide, events, films, shows and people, with prefixes in any order, other-language names,
  initials and typo correction.
- Xtream client: streamed lists that survive type mess, media opens with deadlines and checked ranges, errors that name no server or account.
- Dispatcharr extras: who is on the line and stopping a stream, with every doubt read as unknown.
- Guide: a streaming XMLTV parser that drops filler, repairs times and answers windows from memory.
- Artwork by id: fetched once from public addresses or the engine, resized, cached on disk under a budget.
- Live channels: one connection for every screen, cut into HLS segments without re-encoding, with hours of rewind, reconnects that do not
  show, recordings that are hard links, and conversion by ffmpeg only where a browser needs it.
- Films: a house copy that fills while it plays, MP4 as it is, MKV repackaged with seeking, every sound and subtitle track, and conversion for what a screen cannot play.
- The line: one state machine that decides who may use the provider connection, and a gate nothing can open around.
- Playing: finding the source, joining, sheets when somebody else has the line, questions to other screens, places, history and the next episode fetched ahead.
- Playing for real: the routes under `/api/play`, `/api/line`, `/api/recordings`, `/api/house`, `/api/prompts` and `/m/`, over the live, film and recorder
  packages, with a house log and names for other apps' devices.
- The living room TV is never left hanging: with the TV app's own login, Dispatcharr ends our stream when the TV wants something, and the browser is told
  what the TV switched to, with "Watch it too" and "Take it back" (docs/DISPATCHARR.md).
- Catch-up: programs from the provider's archive start at the moment that was asked for, come in once, free the line early and go on to the program that followed.
- A grant owns its network connections, so the line is passed on when they are known to be closed, not when time has passed.
- The sound and subtitle language somebody picked is remembered for a show, a film or a channel.
- Films are fetched for later only when that cannot leave the TV waiting, else in hours the household sets.
- Recording: on time, from the reel after the fact, from catch-up later, whole series, and through restarts.
- Server settings from flags and `TALLYLAMP_*`, with unattended first run.
- Settings in the environment win at every start, not only the first, and are shown as set there. The log and the Connection page say whether the TV gets the line when it asks,
  and what is missing when it doesn't.
- Programs that have been on stay in the guide for as long as the channel's archive reaches, or a day, so there is something to pick for catch-up.
- `deploy/dispatcharr-lab/handover.py` measures how long an engine turns the next stream away after the last one; the synthetic panel can let go late (`-release`).
- SQLite store for people and what they save, with key aliases, watch progress that never loses a place, daily JSON export and import.
- Household sign-in, profiles with PINs, screen trust, pairing a TV by code and away detection.
- HTTP server: one route policy table, security headers and request guards, event stream with resume, and the routes that need only the store.
- Catalog: the engine's lists on a schedule, useful seconds into a first run, back at once after a restart, and never replaced by half a list. Settings
  and corrections ("not the same", "same as") rebuild it without asking the engine.
- Browsing: Home with one lead picked from what the house is doing and the person's habits, the guide with a filter for programs, games by the hour, walls and
  shelves of films and shows, title pages with what to play next, search and the library. A kid's profile reaches only what is made for kids.
- Household settings with what the lists turned out to hold, and a refresh on request.
- `cmd/fakepanel`, a synthetic Xtream provider with one connection: a demo and a full-size invented catalog, XMLTV guide,
  generated live streams and film files that carry a readable position beacon, procedural artwork, Dispatcharr-shaped
  admin endpoints and controls to make it misbehave.
- Developer tooling: Makefile targets that work on a partial tree, a multi-stage container image (non-root, read-only
  friendly, health check), compose files with an optional GPU, `.env.example`, CI with an image on tags and a manual
  registry cleanup that defaults to a dry run.
- Browser tests in Google Chrome against fakepanel that read the position off the picture: 44 of them, with real playback, two screens, a TV that takes
  the line, a provider that fails and a child. `E2E_IMAGE` runs the same suite against a container image.
- A lab that runs real Dispatcharr (0.34.1 and 0.35.0 pass) against fakepanel and plays a channel through it.
- The player: controls that leave the picture alone, one bar for films and the reel (what is in the house lighter, chapters and programs as gaps, slower when
  pulled away from), surfing with the last picture kept, channel numbers, the channel list, copies and quality in plain words, subtitles and live captions with
  size, background and timing, picture shape, speed, sleep timer, night sound, next episode, record and keep from the reel, other screens, the mini player, and
  every way it can go wrong with its sentence. A reload comes back to the same place.
- The web foundation: design tokens in three themes, the component kit, arrow-key navigation, the typed data layer with an offline shell, the
  player core with the tuning card, the app frame, and a mock house to build and test against without a server.
- Home: one thing that leads, for a channel, a film, an episode or a game, with or without artwork, and rows that keep still while somebody
  looks at them.
- Search over any page: the best answer ready for Enter, columns that do not jump while typing, corrections that say so, recent searches,
  commands after `>`, and letters to press on a TV without a keyboard.
- The Library (it was called Mine): continue watching, favorites with an order and lists, watchlist, shows in progress, recordings with series and
  space, teams, and history with the hours of the week. Removing anything can be undone.
- The API says which channels are on a list, what the channel of a recording is called and which series are recorded, and takes a reminder
  for a game.
- Guide: a grid of every channel by day that scrolls at the speed of the screen, with a reader, keyboard, dragging, days, lists of your own and the
  picture beside it; a now and next list on phones; seven large rows with the picture on top across the room. Record, remind and start over from anywhere.
- Channel page: what is on, the days that can still be watched, every version with what it says and what it is, corrections, recording by time.
- Events: a board of games hour by hour, followed teams first, tournaments as one tile.
- API: `GET /api/reminders`, `PUT` and `DELETE /api/channels/{key}/first`, the channels in `GET /api/lists`, how far the guide reaches.
- Movies and Shows: shelves with ways in, and the wall of everything with filters that live in the address, an honest count, and a scale to jump by
  letter or year.
- Title pages with or without artwork, the copies in plain words with corrections for the curator, seasons that open on the next episode, marks up to here with Undo,
  and bringing a movie into the house with its progress.
- First run in four steps that check themselves, signing a television in with a QR code (drawn here, no library), "Who's watching?" with a PIN pad, and letting a
  new screen in from a phone.
- Settings for the person, the screen and the house with one search over all of them, people with what a kid may see, the disk as it is, and the house log.
- The export leaves out the key that signs push messages, and an import leaves the house's own alone.
- Export and import over HTTP, many watched marks in one request, a kid's reach on profiles, and stopping a movie that is coming in.
- A way back to where somebody was before their place was moved a long way, by a slip or from another screen, in the player and on the title page.
- The next episode is not skipped in silence when the library lacks one: the offer names what is missing and waits.
- The end of a title leaves Replay, Episodes or More like this, and Back on the dimmed picture. The bar shows how far back live goes and what is loaded.

- Details in the background: while nobody watches, the house asks the provider what movies and shows are about and who is in them, one every few seconds, what
  people keep and what is new first, 1,500 a day at most. Pages say more and people can be found in the search. A switch in Storage and recording, progress in About.

- Catch-up begins at the moment that was asked for. What the archive sends before it, up to 59 s, is wound past while the card says where it is going.

- Notifications when Tallylamp is closed: reminders, and "tell me when it's free", on screens that ask for them, through the browser's own push service and readable only by that
  browser. Never on a kid's screen ([docs/NOTIFICATIONS.md](docs/NOTIFICATIONS.md)).
- Other programs of the house: `GET /api/state` says what is on, where, and what records next, and `POST /api/do` plays, pauses, stops and records, with keys an adult makes and takes back
  in Settings. With a Home Assistant example ([docs/INTEGRATIONS.md](docs/INTEGRATIONS.md)).
The first release: a house TV for an IPTV subscription that allows one stream.

### Watching

- A place belongs to the screen where somebody last did something on purpose. A screen that wakes up, reconnects, reloads or is closed no longer undoes a
  rewind made elsewhere, also when its report was held up or the server was started again.
- Going ahead in a movie that is still arriving keeps the running time and the place that was wanted, says so, and gets there by itself.
- Stopping a recording works at any moment, by the server's clock, and says how much is kept or that nothing had come in. A recording of what is on begins with
  what the screen shows.
- One rule, on the server, for "watched" and for offering the next episode, for titles of any length: what led to the next one counts as watched.
- A rewind into the first half minute and starting over are kept.
- Rewinding live over a break in the channel stays on the reel instead of asking the provider's archive.
- The last place before something else is opened travels with that request, so it cannot arrive too late.
- A show's page no longer stays at "Finding the episodes" when they arrived sooner than the page that asked for them.
- Going from one thing to the next no longer meets the tail of our own last stream: the engine is told that it is over, a refusal in the seconds after it is waited out
  without a word, and the lamp never calls our own stream another app's.
- What an adult stops stays stopped. A movie used to ask for the line again at once.
- A movie stops coming in 12 s after the last sign of its screen, unless somebody asked to have it in the house.
- `GET /api/line` looks afresh when no screen is open, for home automation.
- The tuning card asks the house before it says that the provider isn't answering, and gives a slow screen more time and its own words.
- An MP4 with its index at the far end needs two requests until its first picture, not three.
- One person without a PIN is signed in as that person, instead of being asked who they are.
- "Not watched" on a show or a season starts it over, with the places in it.
- A picture that cannot be had is asked for twice, not on every page again, and is no error in the browser's console; nor are the empty subtitle files of the player library.
- The picture beside the guide can be pressed, paused, muted and stopped; it no longer goes missing when one place for it closes as another opens.
- The question about the line draws channels as channels, and does not list again what it already offers to join.
- While a channel is being tuned, its name no longer stands over the last channel's program.
- Who is playing on the other screens is asked for when it is shown and again when it changes; before, a page kept what it knew when it was opened.
- Notices stand beside the channel list over the picture, not on its filter. `/` is Search in the guide too; F filters.
- A category that numbers its films ("64 - Name") is recognized by its rows, so the numbers leave the names.
- A bright logo with black letters stands on light glass. Long words on paper sleeves are no longer cut. A picture that was kept does not fade in.
- The page says once where it lives when it is served under a path.
- Filters chosen from a menu were lost from the address when the menu closed.
- An answer first asked for inside the effect that reads it never arrived there, and a page left waiting when the person changed stayed empty.
- In TV mode Down skipped a short row under the end of a long one, and Right at the end of a row jumped to the row above.
- The server put together: it answers from the saved catalog at once, reads the lists behind that, and on a stop lets go of the provider first.
- First run takes the household's time zone from the browser. A house with one person and no PIN never asks who is watching.
- A replayed program can be skipped through to its end, offers what came next, and shows the whole program on the bar.
- When a TV app takes the line, the screen offers to watch along or, for adults, to take it back. Sound and subtitle choices follow a person to other screens.
- Settings say whether the TV gets the line when it asks, and when movies are brought in because of that.
- `TALLYLAMP_GPU` names the graphics card; without it the first one is used.
- Live TV brought in once and played by every screen from the server's disk, with hours of rewind and reconnects that
  do not show. H.264 with AAC passes through without re-encoding.
- Movies and shows fetched ahead of the viewer, MP4 as it is and MKV repackaged, with exact seeking, every sound and
  subtitle track, resume, and the next episode fetched ahead.
- Conversion with ffmpeg, on an AMD or Intel graphics chip when there is one, for what a screen cannot play and for
  smaller copies away from home.
- A tuning card that shows which step a new channel is on, channel surfing with the picture kept, a mini player,
  picture in picture, subtitles and live captions, night sound and a sleep timer.
- Replay from the provider's archive, and recordings on time, from what is already in the house, from the archive later,
  or for a whole series.

### One line, several people

- A logo nobody has looked at yet gets the right glass behind it on its first showing, and the logos of the lineup are fetched ahead.
- A TV that came on a moment before somebody pressed play is named, instead of blaming the provider.
- A source that never showed a picture gives the line back at once.
- "Live" stays "Live" after a tune that began some seconds behind.
- A page opened right after closing the player offers to resume; it could still say Play when it was quicker than the last save.
- On a weak or busy screen the question of who gets the line could close by itself.
- Back right after closing a sheet goes back; it used to do nothing.
- A place counts from half a minute in, so skipping ahead and leaving is remembered.
- "My channels" holds every channel of a country the curator does not know.
- Requests that are safe to repeat are repeated once when the network changes under them, and artwork that failed is asked for again.
- Undo after "Record every episode" takes back the whole wish.
- What every copy of a film or an episode really holds: picture, HDR, sound, subtitles, size. It comes from the provider's own look at the file, is corrected by the file's header, and
  overrules the label ("Labelled 4K, really 1080p"). *Copies* compares them by language, says what this screen makes of each and why one of them plays, and remembers another choice.
- One order for all copies: a language you understand, what this screen shows as it is, then picture, HDR, surround sound and the subtitles you want. Preferences for picture, sound and when subtitles are on.
- Walls can be narrowed to 4K, HDR, 5.1 sound and subtitles, and say for how many titles that is known. Search understands "4k", "hdr" and "5.1" with a name. Cards mark what is known to be 4K or HDR.
- Converted sound keeps 5.1 on a screen with the loudspeakers for it, and no longer clips in stereo. HDR and Dolby Vision are signalled in the segments and playlists.
- Subtitles are on by default when nobody speaks a language you watch in.
- On a slow server nothing ever played: every feed was given up after 5 s and the next one started from nothing. The house now learns how long its server
  usually takes, gives the first feed at least twice that, leaves one that says no at once, and never hangs up on one that has begun to send. The words
  on the test card go by what is usual here.
- A film or a show that a TV app plays has its real title, season, episode and poster in the lamp and the sheets, with a word before a kids' show is ended.
- A title page could go on "Finding the episodes" for good when the answer came before the browser was listening.
- What a TV app has finished, or left paused for long, no longer counts as somebody watching.
- Messages over the picture no longer cover the name of the channel being surfed to.
- One state machine decides who may use the provider connection; nothing opens media around it.
- When somebody else has it, a sheet says who and what, and offers to watch along, ask, switch or wait.
- With Dispatcharr and the TV app's own login, the TV gets the line whenever it asks, and the browser is told what it
  switched to.

### Finding things

- Home with one thing that leads, the guide as a grid and as a list on phones, games by the hour with followed teams,
  movie and show walls with filters, title pages with every copy, and search over everything with typos forgiven.
- Curation of messy provider lists: channels with their versions, local stations by market, events with every slot that
  carries them, films and shows with their copies, and corrections that survive renames. Nothing is deleted from view.
- Favorites, lists, watchlist, continue watching, history, reminders, hiding, and undo.

### The house

- A household password, profiles with PINs, a kid's profile and kid's screens, pairing a TV by code, and one screen
  controlling another.
- Keyboard, remote, gamepad and touch; a TV mode; evening, daylight and black themes; an installable app over HTTPS.
- Setup in four steps or from the environment, settings for everything, export and import, and a daily export.

### Running it

- One small Go server with the web app inside and an SQLite database. A container image that runs with a read-only
  root file system and no privileges, compose files with an optional graphics card, and a demo stack with an invented
  provider (`deploy/compose.demo.yml`).
