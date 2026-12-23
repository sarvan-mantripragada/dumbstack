import { Maximize, SquareTerminal } from "lucide-react";
import { hostQuery } from "./hosts";
import { useEffect, useRef } from "react";
import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import "@xterm/xterm/css/xterm.css";
export default function Console({ id }: { id: string }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = ref.current!,
      term = new Terminal({ fontSize: 14 }),
      fit = new FitAddon();
    term.loadAddon(fit);
    term.open(el);
    const observer = new ResizeObserver(() => fit.fit());
    observer.observe(el);
    let socket: WebSocket,
      done = false,
      timer: number;
    function connect() {
      socket = new WebSocket(
        (location.protocol === "http:" ? "ws://" : "wss://") + location.host + "/console/" + id + hostQuery,
      );
      socket.binaryType = "arraybuffer";
      socket.onmessage = (m) => term.write(new Uint8Array(m.data));
      socket.onopen = () => term.focus();
      socket.onclose = () => {
        if (!done) {
          term.writeln("\r\nDisconnected · reconnecting");
          timer = window.setTimeout(connect, 4000);
        }
      };
    }
    connect();
    term.onData((data) => {
      if (socket.readyState === 1) socket.send(data);
    });
    return () => {
      done = true;
      clearTimeout(timer);
      socket.close();
      observer.disconnect();
      term.dispose();
    };
  }, [id]);
  return (
    <section>
      <div className="between">
        <h2 className="console-title">
          <SquareTerminal />
          Console
        </h2>
        {document.fullscreenEnabled && (
          <button
            className="link"
            onClick={() =>
              ref.current
                ?.requestFullscreen()
                .then(() => ref.current?.querySelector("textarea")?.focus())
                .catch(() => ref.current?.querySelector("textarea")?.focus())
            }
          >
            <Maximize /> Fullscreen
          </button>
        )}
      </div>
      <div ref={ref} className="bg-black p-2 h-96 mt-3" />
    </section>
  );
}
