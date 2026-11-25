"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useParams } from "next/navigation";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { ApiError, api, errorMessage } from "../../../../lib/api";
import { useSession } from "../../../../lib/session";
import { bookingNeedsApproval, facilityManagerRoles, hasRole, type Data, type Facility, type Reservation } from "../../../../lib/types";
import { Badge, Button, Card, ErrorBanner, Field, Input, Loading, PageHeader, Table } from "../../../ui";
import { RecordForm } from "../../../forms";
import { EmptyState } from "../../dashboard/components";

const bookSchema = z
  .object({
    date: z.string().min(1, "Pick a date."),
    start: z.string().min(1, "Pick a start time."),
    end: z.string().min(1, "Pick an end time."),
    purpose: z.string().trim().min(1, "Say what the booking is for."),
  })
  .refine((values) => values.end > values.start, { message: "End must be after start.", path: ["end"] })
  .refine((values) => new Date(`${values.date}T${values.start}`) > new Date(), { message: "Pick a time in the future.", path: ["start"] });
type BookValues = z.infer<typeof bookSchema>;

const dateTime = new Intl.DateTimeFormat(undefined, { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
const time = new Intl.DateTimeFormat(undefined, { hour: "2-digit", minute: "2-digit" });

// bookingError explains why a booking was refused: a class from the published
// timetable, or another booking.
function bookingError(error: unknown): string {
  if (error instanceof ApiError && error.status === 409) {
    return /class/.test(error.message) ? "The room has a class at that time in the published timetable." : "The room is already booked for part of that time.";
  }
  return errorMessage(error);
}

function BookingForm({ roomId, needsApproval }: { roomId: string; needsApproval: boolean }) {
  const queryClient = useQueryClient();
  const {
    register,
    handleSubmit,
    reset,
    formState: { errors },
  } = useForm<BookValues>({ resolver: zodResolver(bookSchema) });
  const book = useMutation({
    mutationFn: (values: BookValues) =>
      api<Data<Reservation>>(`/facilities/${roomId}/reservations`, {
        method: "POST",
        body: {
          // Times are entered in the user's time zone and sent as UTC.
          starts_at: new Date(`${values.date}T${values.start}`).toISOString(),
          ends_at: new Date(`${values.date}T${values.end}`).toISOString(),
          purpose: values.purpose,
        },
      }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["reservations", roomId] });
      queryClient.invalidateQueries({ queryKey: ["my-reservations"] });
      reset();
    },
  });

  return (
    <Card className="p-5">
      <h2 className="mb-4 text-base font-semibold text-slate-900">Book this room</h2>
      <form onSubmit={handleSubmit((values) => book.mutate(values))} noValidate className="space-y-4">
        {book.error ? (
          <ErrorBanner message={bookingError(book.error)} />
        ) : null}
        {book.isSuccess ? (
          book.data.data.status === "pending" ? (
            <p role="status" className="rounded-lg bg-amber-50 px-4 py-3 text-sm text-amber-800">
              Request sent. The time is held for you until a facility manager approves it; you will get a notification.
            </p>
          ) : (
            <p role="status" className="rounded-lg bg-emerald-50 px-4 py-3 text-sm text-emerald-800">
              Booked.
            </p>
          )
        ) : null}
        {needsApproval ? <p className="text-sm text-slate-500">Student bookings need a facility manager&apos;s approval.</p> : null}
        <Field label="Date" htmlFor="date" error={errors.date?.message}>
          <Input id="date" type="date" aria-invalid={!!errors.date} {...register("date")} />
        </Field>
        <div className="grid grid-cols-2 gap-3">
          <Field label="Start" htmlFor="start" error={errors.start?.message}>
            <Input id="start" type="time" aria-invalid={!!errors.start} {...register("start")} />
          </Field>
          <Field label="End" htmlFor="end" error={errors.end?.message}>
            <Input id="end" type="time" aria-invalid={!!errors.end} {...register("end")} />
          </Field>
        </div>
        <Field label="Purpose" htmlFor="purpose" error={errors.purpose?.message}>
          <Input id="purpose" aria-invalid={!!errors.purpose} {...register("purpose")} />
        </Field>
        <Button type="submit" disabled={book.isPending} className="w-full">
          {book.isPending ? "Sending…" : needsApproval ? "Request booking" : "Book"}
        </Button>
      </form>
    </Card>
  );
}

export default function RoomPage() {
  const { id } = useParams<{ id: string }>();
  const queryClient = useQueryClient();
  const session = useSession();
  const isManager = hasRole(session.data?.role, facilityManagerRoles);
  const [editing, setEditing] = useState(false);

  const room = useQuery({ queryKey: ["facility", id], queryFn: () => api<Data<Facility>>(`/facilities/${id}`).then((b) => b.data) });
  const reservations = useQuery({
    queryKey: ["reservations", id],
    queryFn: () => api<Data<Reservation[]>>(`/facilities/${id}/reservations`).then((b) => (b.data ?? []).sort((a, b) => a.starts_at.localeCompare(b.starts_at))),
    enabled: room.isSuccess,
  });
  const cancel = useMutation({
    mutationFn: (reservationId: number) => api(`/reservations/${reservationId}`, { method: "DELETE" }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["reservations", id] }),
  });
  const approve = useMutation({
    mutationFn: (reservationId: number) => api(`/reservations/${reservationId}/approve`, { method: "POST" }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["reservations", id] });
      queryClient.invalidateQueries({ queryKey: ["pending-reservations"] });
    },
  });

  if (room.isPending) return <Loading />;
  if (room.error) {
    return (
      <>
        <PageHeader eyebrow="Facilities" title="Room" />
        <ErrorBanner message={room.error instanceof ApiError && room.error.status === 404 ? "This room does not exist." : errorMessage(room.error)} />
        <Link href="/rooms" className="mt-4 inline-block text-sm font-medium text-indigo-700 hover:underline">
          Back to rooms
        </Link>
      </>
    );
  }

  const facility = room.data;
  return (
    <>
      <Link href="/rooms" className="text-sm font-medium text-indigo-700 hover:underline">
        ← Rooms
      </Link>
      <PageHeader
        eyebrow={facility.code}
        title={facility.name}
        description={`${facility.capacity} seats · ${facility.is_laboratory ? "Laboratory" : "Classroom"}`}
        action={
          <div className="flex items-center gap-3">
            {facility.is_active ? <Badge tone="green">Active</Badge> : <Badge tone="gray">Inactive</Badge>}
            {isManager && !editing ? (
              <Button variant="secondary" onClick={() => setEditing(true)}>
                Edit room
              </Button>
            ) : null}
          </div>
        }
      />
      {editing ? (
        <RecordForm
          title="Edit room"
          fields={[
            { name: "name", label: "Name" },
            { name: "code", label: "Code" },
            { name: "capacity", label: "Capacity", type: "number" },
            { name: "is_laboratory", label: "Laboratory", type: "checkbox" },
            { name: "is_active", label: "Can be booked", type: "checkbox" },
          ]}
          initial={facility}
          submit={(body) => ({ path: `/facilities/${id}`, method: "PATCH", body })}
          onDone={() => setEditing(false)}
          onCancel={() => setEditing(false)}
        />
      ) : null}
      <div className="grid grid-cols-1 gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]">
        <section aria-labelledby="bookings-heading">
          <h2 id="bookings-heading" className="mb-1 text-lg font-semibold text-slate-900">
            Bookings
          </h2>
          <p className="mb-4 text-sm text-slate-500">Next 30 days.</p>
          {cancel.error || approve.error ? (
            <div className="mb-4">
              <ErrorBanner message={errorMessage(cancel.error ?? approve.error)} />
            </div>
          ) : null}
          {reservations.isPending ? (
            <Loading />
          ) : reservations.error ? (
            <ErrorBanner message={errorMessage(reservations.error)} />
          ) : reservations.data.length === 0 ? (
            <EmptyState title="No bookings." description="The room is free for the next 30 days." />
          ) : (
            <Table head={["When", "Purpose", ""]}>
              {reservations.data.map((item) => {
                const mine = item.reserved_by === session.data?.user_id;
                return (
                  <tr key={item.id}>
                    <td className="whitespace-nowrap px-5 py-4 tabular-nums text-slate-700">
                      {dateTime.format(new Date(item.starts_at))}–{time.format(new Date(item.ends_at))}
                    </td>
                    <td className="px-5 py-4 text-slate-600">
                      {item.purpose}
                      {mine ? (
                        <span className="ml-2">
                          <Badge tone="blue">Yours</Badge>
                        </span>
                      ) : null}
                      {item.status === "pending" ? (
                        <span className="ml-2">
                          <Badge tone="amber">Pending approval</Badge>
                        </span>
                      ) : null}
                    </td>
                    <td className="space-x-2 whitespace-nowrap px-5 py-4 text-right">
                      {isManager && item.status === "pending" ? (
                        <Button variant="secondary" disabled={approve.isPending} onClick={() => approve.mutate(item.id)}>
                          Approve
                        </Button>
                      ) : null}
                      {mine || isManager ? (
                        <Button
                          variant="danger"
                          disabled={cancel.isPending}
                          onClick={() => {
                            if (window.confirm("Cancel this booking?")) cancel.mutate(item.id);
                          }}
                        >
                          Cancel
                        </Button>
                      ) : null}
                    </td>
                  </tr>
                );
              })}
            </Table>
          )}
        </section>
        {facility.is_active ? <BookingForm roomId={id} needsApproval={bookingNeedsApproval(session.data?.role)} /> : null}
      </div>
    </>
  );
}
