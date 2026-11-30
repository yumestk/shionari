type Cancelable = { cancel(): void | PromiseLike<void> };

export class LatestRequest {
  private pending?: Cancelable;
  private generation = 0;

  cancel() {
    this.generation += 1;
    if (this.pending) void Promise.resolve(this.pending.cancel()).catch(() => {});
    this.pending = undefined;
  }

  track(request: Cancelable) {
    this.cancel();
    this.pending = request;
    const generation = this.generation;
    return () => generation === this.generation;
  }
}
