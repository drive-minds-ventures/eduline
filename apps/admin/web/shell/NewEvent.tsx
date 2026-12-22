// The "New event" quick button: the calendar's own form, on any page. It suggests the next whole hour.
import { useState } from 'react';
import { EventForm } from '../screens/CalendarGrid';

export default function NewEvent({ onClose }: { onClose: () => void }) {
  const [at] = useState(() => Math.ceil(Date.now() / 36e5) * 36e5);
  return <EventForm pick start={new Date(at)} end={new Date(at + 36e5)} onClose={onClose} />;
}
