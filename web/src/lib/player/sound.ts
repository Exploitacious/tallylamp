/**
 * Night sound: quiet talking comes up and explosions come down, so nobody rides the volume with a child asleep next door.
 *
 * Once an element is led through an audio graph there is no way back, and a graph that may not run is silence. So nothing is
 * built until somebody asks for it with a press, turning it off leads the sound straight through, and Apple's own player, which
 * gives a graph nothing for HLS, is left alone.
 */
export class NightSound {
  #context: AudioContext | undefined;
  #source: MediaElementAudioSourceNode | undefined;
  #chain: { in: DynamicsCompressorNode; out: GainNode } | undefined;
  #on = false;

  /** `own` is true when the browser plays HLS itself. */
  static can(own: boolean): boolean {
    return !own && typeof AudioContext === 'function';
  }

  /** Call it from a press. False when this browser would not let us. */
  async set(video: HTMLVideoElement, on: boolean): Promise<boolean> {
    if (!on && !this.#source) return true;
    try {
      if (!this.#context) {
        const context = new AudioContext({ latencyHint: 'playback' });
        // Asked first: led through a graph that stays asleep, the element would go silent.
        await context.resume();
        if (context.state !== 'running') {
          await context.close();
          return false;
        }
        this.#context = context;
        this.#source = context.createMediaElementSource(video);
        const squeeze = context.createDynamicsCompressor();
        squeeze.threshold.value = -34;
        squeeze.knee.value = 26;
        squeeze.ratio.value = 4;
        squeeze.attack.value = 0.012;
        squeeze.release.value = 0.32;
        const lift = context.createGain();
        lift.gain.value = 1.35;
        squeeze.connect(lift);
        lift.connect(context.destination);
        this.#chain = { in: squeeze, out: lift };
      }
      this.#on = on;
      this.#source!.disconnect();
      this.#source!.connect(on ? this.#chain!.in : this.#context.destination);
      return true;
    } catch (err) {
      console.warn('night sound is not possible here', err);
      return false;
    }
  }
  get on(): boolean {
    return this.#on;
  }
  /** A phone call or another app can put the graph to sleep. Called whenever playing starts. */
  wake(): void {
    if (this.#context && this.#context.state !== 'running')
      this.#context.resume().catch((err: unknown) => console.warn('the sound did not come back', err));
  }
}
