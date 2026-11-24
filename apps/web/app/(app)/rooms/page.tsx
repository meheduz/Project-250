"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { api, errorMessage } from "../../../lib/api";
import { useSession } from "../../../lib/session";
import { facilityManagerRoles, hasRole, type Data, type Facility, type Reservation } from "../../../lib/types";
import { Badge, Button, Card, ErrorBanner, Field, Input, Loading, PageHeader, Table } from "../../ui";
import { EmptyState } from "../dashboard/components";

const createSchema = z.object({
  name: z.string().trim().min(1, "Enter a name."),
  code: z.string().trim().min(1, "Enter a code."),
  capacity: z.number({ message: "Enter a number." }).int("Use a whole number.").min(1, "Must be at least 1."),
  is_laboratory: z.boolean(),
});
type CreateValues = z.infer<typeof createSchema>;

function CreateRoomForm({ onDone }: { onDone: () => void }) {
  const queryClient = useQueryClient();
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<CreateValues>({ resolver: zodResolver(createSchema), defaultValues: { is_laboratory: false } });
  const create = useMutation({
    mutationFn: (values: CreateValues) => api<Data<Facility>>("/facilities", { method: "POST", body: values }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["facilities"] });
      onDone();
    },
  });

  return (
    <Card className="mb-6 p-5">
      <h2 className="mb-4 text-base font-semibold text-slate-900">New room</h2>
      <form onSubmit={handleSubmit((values) => create.mutate(values))} noValidate className="grid gap-4 sm:grid-cols-3">
        {create.error ? (
          <div className="sm:col-span-3">
            <ErrorBanner message={errorMessage(create.error)} />
          </div>
        ) : null}
        <Field label="Name" htmlFor="name" error={errors.name?.message}>
          <Input id="name" aria-invalid={!!errors.name} {...register("name")} />
        </Field>
        <Field label="Code" htmlFor="code" error={errors.code?.message} hint="Must be unique, e.g. a building and room number.">
          <Input id="code" aria-invalid={!!errors.code} {...register("code")} />
        </Field>
        <Field label="Capacity" htmlFor="capacity" error={errors.capacity?.message}>
          <Input id="capacity" type="number" min={1} aria-invalid={!!errors.capacity} {...register("capacity", { valueAsNumber: true })} />
        </Field>
        <label className="flex items-center gap-2 text-sm text-slate-700 sm:col-span-3">
          <input type="checkbox" className="size-4 rounded border-slate-300 text-indigo-600" {...register("is_laboratory")} />
          This room is a laboratory
        </label>
        <div className="flex gap-2 sm:col-span-3">
          <Button type="submit" disabled={create.isPending}>
            {create.isPending ? "Creating…" : "Create room"}
          </Button>
          <Button type="button" variant="secondary" onClick={onDone}>
            Cancel
          </Button>
        </div>
      </form>
    </Card>
  );
}

const when = new Intl.DateTimeFormat(undefined, { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
const until = new Intl.DateTimeFormat(undefined, { hour: "2-digit", minute: "2-digit" });

function period(item: Reservation) {
  return `${when.format(new Date(item.starts_at))}–${until.format(new Date(item.ends_at))}`;
}

// BookingRequests lets a facility manager or administrator decide students'
// pending bookings.
function BookingRequests() {
  const queryClient = useQueryClient();
  const requests = useQuery({
    queryKey: ["pending-reservations"],
    queryFn: () => api<Data<Reservation[]>>("/reservations/pending").then((b) => b.data ?? []),
  });
  const refresh = () => {
    queryClient.invalidateQueries({ queryKey: ["pending-reservations"] });
    queryClient.invalidateQueries({ queryKey: ["reservations"] });
  };
  const approve = useMutation({
    mutationFn: (id: number) => api(`/reservations/${id}/approve`, { method: "POST" }),
    onSuccess: refresh,
  });
  const reject = useMutation({
    mutationFn: ({ id, reason }: { id: number; reason: string }) => api(`/reservations/${id}/reject`, { method: "POST", body: { reason } }),
    onSuccess: () => {
      setRejecting(null);
      refresh();
    },
  });
  // The request being rejected, and the reason typed for the student.
  const [rejecting, setRejecting] = useState<number | null>(null);
  const [reason, setReason] = useState("");
  if (requests.isPending || (!requests.error && requests.data.length === 0)) return null;

  return (
    <section aria-labelledby="requests-heading" className="mb-8">
      <h2 id="requests-heading" className="mb-1 text-lg font-semibold text-slate-900">
        Booking requests
      </h2>
      <p className="mb-4 text-sm text-slate-500">Students&apos; bookings waiting for a decision. The requester is notified either way.</p>
      {requests.error || approve.error || reject.error ? (
        <div className="mb-4">
          <ErrorBanner message={errorMessage(requests.error ?? approve.error ?? reject.error)} />
        </div>
      ) : null}
      {requests.data && requests.data.length > 0 ? (
        <Table head={["When", "Room", "Requested by", "Purpose", ""]}>
          {requests.data.map((item) => (
            <tr key={item.id}>
              <td className="whitespace-nowrap px-5 py-4 tabular-nums text-slate-700">{period(item)}</td>
              <td className="px-5 py-4">
                <Link href={`/rooms/${item.facility_id}`} className="font-medium text-indigo-700 hover:underline">
                  {item.facility_name}
                </Link>
                <p className="font-mono text-xs text-slate-500">{item.facility_code}</p>
              </td>
              <td className="px-5 py-4 text-slate-600">{item.requester_name || "—"}</td>
              <td className="px-5 py-4 text-slate-600">{item.purpose}</td>
              <td className="px-5 py-4 text-right">
                {rejecting === item.id ? (
                  <form
                    className="flex flex-col items-stretch gap-2 text-left sm:items-end"
                    onSubmit={(event) => {
                      event.preventDefault();
                      reject.mutate({ id: item.id, reason: reason.trim().slice(0, 500) });
                    }}
                  >
                    <label htmlFor={`reason-${item.id}`} className="text-xs font-medium text-slate-700">
                      Reason (optional, the student will see it)
                    </label>
                    <Input id={`reason-${item.id}`} value={reason} maxLength={500} onChange={(event) => setReason(event.target.value)} autoFocus />
                    <div className="space-x-2 whitespace-nowrap">
                      <Button type="submit" variant="danger" disabled={reject.isPending}>
                        Reject request
                      </Button>
                      <Button type="button" variant="secondary" disabled={reject.isPending} onClick={() => setRejecting(null)}>
                        Keep it
                      </Button>
                    </div>
                  </form>
                ) : (
                  <div className="space-x-2 whitespace-nowrap">
                    <Button disabled={approve.isPending || reject.isPending} onClick={() => approve.mutate(item.id)}>
                      Approve
                    </Button>
                    <Button
                      variant="danger"
                      disabled={approve.isPending || reject.isPending}
                      onClick={() => {
                        setReason("");
                        setRejecting(item.id);
                      }}
                    >
                      Reject
                    </Button>
                  </div>
                )}
              </td>
            </tr>
          ))}
        </Table>
      ) : null}
    </section>
  );
}

// MyBookings lists the signed-in user's upcoming bookings and requests.
function MyBookings() {
  const mine = useQuery({
    queryKey: ["my-reservations"],
    queryFn: () => api<Data<Reservation[]>>("/me/reservations").then((b) => b.data ?? []),
  });
  if (!mine.data || mine.data.length === 0) return null;
  return (
    <section aria-labelledby="mine-heading" className="mb-8">
      <h2 id="mine-heading" className="mb-4 text-lg font-semibold text-slate-900">
        Your bookings
      </h2>
      <Table head={["When", "Room", "Purpose", "Status"]}>
        {mine.data.map((item) => (
          <tr key={item.id}>
            <td className="whitespace-nowrap px-5 py-4 tabular-nums text-slate-700">{period(item)}</td>
            <td className="px-5 py-4">
              <Link href={`/rooms/${item.facility_id}`} className="font-medium text-indigo-700 hover:underline">
                {item.facility_name}
              </Link>
            </td>
            <td className="px-5 py-4 text-slate-600">{item.purpose}</td>
            <td className="px-5 py-4">{item.status === "pending" ? <Badge tone="amber">Pending approval</Badge> : <Badge tone="green">Approved</Badge>}</td>
          </tr>
        ))}
      </Table>
    </section>
  );
}

export default function RoomsPage() {
  const session = useSession();
  const canManage = hasRole(session.data?.role, facilityManagerRoles);
  const [creating, setCreating] = useState(false);
  const rooms = useQuery({ queryKey: ["facilities"], queryFn: () => api<Data<Facility[]>>("/facilities").then((b) => b.data ?? []) });

  return (
    <>
      <PageHeader
        eyebrow="Facilities"
        title="Rooms"
        description="Classrooms and laboratories that can be booked."
        action={canManage && !creating ? <Button onClick={() => setCreating(true)}>New room</Button> : null}
      />
      {creating ? <CreateRoomForm onDone={() => setCreating(false)} /> : null}
      {canManage ? <BookingRequests /> : null}
      <MyBookings />
      {rooms.isPending ? (
        <Loading />
      ) : rooms.error ? (
        <ErrorBanner message={errorMessage(rooms.error)} />
      ) : rooms.data.length === 0 ? (
        <EmptyState title="No rooms yet." description={canManage ? "Add the first room with New room." : "A facility manager needs to add rooms first."} />
      ) : (
        <Table head={["Room", "Capacity", "Type", "Status"]}>
          {rooms.data.map((room) => (
            <tr key={room.id} className="hover:bg-slate-50">
              <td className="px-5 py-4">
                <Link href={`/rooms/${room.id}`} className="font-medium text-indigo-700 hover:underline">
                  {room.name}
                </Link>
                <p className="font-mono text-xs text-slate-500">{room.code}</p>
              </td>
              <td className="px-5 py-4 tabular-nums text-slate-600">{room.capacity}</td>
              <td className="px-5 py-4 text-slate-600">{room.is_laboratory ? "Laboratory" : "Classroom"}</td>
              <td className="px-5 py-4">{room.is_active ? <Badge tone="green">Active</Badge> : <Badge tone="gray">Inactive</Badge>}</td>
            </tr>
          ))}
        </Table>
      )}
    </>
  );
}
