import type { EventRow } from "../api/types";
import { cn } from "../lib/format";

interface EventFeedProps {
  events: EventRow[];
  limit?: number;
}

export function EventFeed({ events, limit }: EventFeedProps) {
  const visible = typeof limit === "number" ? events.slice(0, limit) : events;
  return (
    <ul className="event-feed">
      {visible.map((event) => (
        <li className="event-row" key={event.id}>
          <time className="event-row__time">{event.time}</time>
          <span
            className={cn("event-row__dot", event.type === "Warning" ? "event-row__dot--warning" : "event-row__dot--normal")}
            aria-label={event.type === "Warning" ? "Предупреждение" : "Событие"}
          />
          <div className="event-row__body">
            <div className="event-row__object">
              <span className="event-row__ns">{event.namespace}</span>
              <span className="event-row__slash">/</span>
              <span className="event-row__name">{event.object}</span>
            </div>
            <p className="event-row__message">{event.message}</p>
          </div>
          {event.count > 1 ? <span className="event-row__count">×{event.count}</span> : null}
        </li>
      ))}
    </ul>
  );
}
