// Runs `run` after a call: `delay` ms later, or later still so that two runs are at least
// `interval` ms apart. Calls made while a run is waiting are covered by it.
export const createThrottle = (run: () => void, interval: number, delay: number) => {
  let last = -Infinity;
  let timer: ReturnType<typeof setTimeout> | undefined;
  return {
    call: () => {
      if (timer !== undefined) return;
      timer = setTimeout(() => {
        timer = undefined;
        last = Date.now();
        run();
      }, Math.max(delay, last + interval - Date.now()));
    },
    cancel: () => {
      clearTimeout(timer);
      timer = undefined;
    },
  };
};
