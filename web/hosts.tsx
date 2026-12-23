import { Server, Laptop } from "lucide-react";

const single = document.querySelector<HTMLMetaElement>('meta[name="dumbstack-host"]')?.content;
const selection = new URLSearchParams(location.search).get("host");
export const laptop = !single && selection === "laptop";
export const hostName = laptop ? "Laptop" : single || "server";
export const hostQuery = laptop ? "?host=laptop" : "?host=server";

export function Hosts({ busy = false }: { busy?: boolean }) {
  if (single === "local") return <div className="hosts"><Laptop size={17} />This computer</div>;
  if (single === "lan") return <div className="hosts"><Server size={17} />Private LAN</div>;
  if (single) return <div className="hosts"><Server size={17} />{single}</div>;
  const route = location.hash.split("/")[0];
  const destination =
    route === "#instance" ? "#instances" : route || "#dashboard";
  return (
    <div className="hosts" role="navigation" aria-label="Select host">
      {(
        [
          ["server", "server", Server],
          ["laptop", "Laptop", Laptop],
        ] as const
      ).map(([id, name, Icon]) => (
        <a
          key={id}
          aria-current={
            (laptop ? "laptop" : "server") === id ? "page" : undefined
          }
          aria-disabled={busy || undefined}
          onClick={(ev) => {
            if ((laptop ? "laptop" : "server") === id) ev.preventDefault();
          }}
          href={busy ? undefined : "/?host=" + id + destination}
        >
          <Icon size={17} />
          {name}
        </a>
      ))}
    </div>
  );
}
