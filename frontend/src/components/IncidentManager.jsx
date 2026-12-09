import { CalendarDays, Clock3, MapPin, ShieldCheck } from "lucide-react";
import { useResource } from "../api";
import { Empty, ErrorMessage, Loading, Refresh, SectionHeader } from "./UI";

export function dutyTime(duty, timezone) {
  const date = (value) =>
    new Date(value).toLocaleDateString(undefined, {
      timeZone: timezone,
      day: "numeric",
      month: "short",
    });
  const time = (value) =>
    new Date(value).toLocaleTimeString(undefined, {
      timeZone: timezone,
      hour: "2-digit",
      minute: "2-digit",
    });
  if (duty.all_day) {
    // iCalendar all-day end dates are exclusive, including across DST changes.
    const first = date(duty.start);
    const last = date(new Date(duty.end).getTime() - 1);
    return first === last ? "All day" : `All day · ${first} → ${last}`;
  }
  return `${date(duty.start)}, ${time(duty.start)} → ${date(duty.end)}, ${time(duty.end)}`;
}

export default function IncidentManager() {
  const overview = useResource("/api/incident-manager", {
    timezone: "Europe/Amsterdam",
    duties: [],
  });
  const timezone = overview.data.timezone;
  return (
    <>
      <SectionHeader
        eyebrow="A LITTLE PEACE OF MIND"
        title="Know who’s on call."
        description="Your incident-manager duties for today and the next 13 days."
      >
        <Refresh loading={overview.loading} onClick={overview.refresh} />
      </SectionHeader>
      <div className="calendar-banner">
        <ShieldCheck size={27} strokeWidth={1.4} />
        <div>
          <strong>The next two weeks, at a glance.</strong>
          <p>Calendar times and notification schedules use {timezone}.</p>
        </div>
        <span className="pill">READ ONLY</span>
      </div>
      <ErrorMessage>{overview.error}</ErrorMessage>
      {overview.loading && !overview.data.duties.length ? (
        <Loading>Checking the calendar…</Loading>
      ) : !overview.error && !overview.data.duties.length ? (
        <Empty icon={CalendarDays} title="Nothing on the calendar">
          No incident-manager duties found for the upcoming 14 days.
        </Empty>
      ) : (
        <div className="duty-list">
          {overview.data.duties.map((duty, index) => (
            <article className="duty-card panel" key={`${duty.start}-${index}`}>
              <div className="date-tile">
                <span>
                  {new Date(duty.start).toLocaleDateString(undefined, {
                    timeZone: timezone,
                    month: "short",
                  })}
                </span>
                <strong>
                  {new Date(duty.start).toLocaleDateString(undefined, {
                    timeZone: timezone,
                    day: "2-digit",
                  })}
                </strong>
              </div>
              <div className="duty-body">
                <h2>{duty.summary || "Incident manager duty"}</h2>
                <p className="icon-line">
                  <Clock3 size={14} />
                  {dutyTime(duty, timezone)}
                </p>
                {duty.location && (
                  <p className="icon-line">
                    <MapPin size={14} />
                    {duty.location}
                  </p>
                )}
                {duty.description && (
                  <p className="duty-description">{duty.description}</p>
                )}
              </div>
            </article>
          ))}
        </div>
      )}
      <p className="small-note">
        Read-only calendar overview. Notification emails are sent by the
        server’s scheduled worker, not by opening this page.
      </p>
    </>
  );
}
