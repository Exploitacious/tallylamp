#!/bin/sh
# Makes the films of the ear's end-to-end test: five minutes each, one sound track without a
# language, speech made by espeak-ng on this machine, and in one English subtitles burned in.
set -eu
out=${1:?usage: $0 DIR}
mkdir -p "$out"
cd "$out"
font=/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf

printf 'What are you doing here?' > a.txt
printf 'I do not know what you mean.' > b.txt
printf 'We have to go now, come with me.' > c.txt
line() { echo "drawtext=fontfile=$font:textfile=$1:fontsize=26:fontcolor=white:borderw=2:bordercolor=black:x=(w-tw)/2:y=h-48:enable='between(mod(t,12),$2,$3)'"; }
subtitles="$(line a.txt 0 4),$(line b.txt 4 8),$(line c.txt 8 12)"

film() { # NAME VOICE WORDS FILTER
	espeak-ng -v "$2" -s 145 -w "$1.wav" "$3"
	ffmpeg -v error -nostdin -y -f lavfi -i "color=c=0x263040:s=640x360:r=10:d=300" -stream_loop -1 -i "$1.wav" \
		-map 0:v -map 1:a -t 300 -vf "noise=alls=6:allf=t$4" -c:v libx264 -preset ultrafast -crf 30 -g 50 -pix_fmt yuv420p \
		-c:a aac -b:a 64k -metadata:s:a:0 language=und "$1.mkv"
}
film german-subtitled de "Guten Morgen. Heute ist das Wetter wirklich schön. Wollen wir zusammen in den Park gehen und spazieren? Am Abend möchte ich mit meiner Mutter etwas Leckeres essen. In der Schule habe ich viele Freunde getroffen." ",$subtitles"
film french fr-fr "Bonjour. Il fait vraiment beau aujourd'hui. Voulez-vous vous promener avec moi dans le parc ? Ce soir, je voudrais manger quelque chose de délicieux avec ma mère. À l'école, j'ai rencontré beaucoup d'amis." ""
film english en-us "Good morning. The weather is really nice today. Would you like to walk in the park with me? Tonight I want to eat something delicious with my mother. At school I met many friends and we talked." ""
