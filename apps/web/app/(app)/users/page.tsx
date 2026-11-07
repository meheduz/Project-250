"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { api, errorMessage } from "../../../lib/api";
import { useList } from "../../../lib/query";
import { useSession } from "../../../lib/session";
import { hasRole, manageableRoles, roleLabels, roles, userCreatorRoles, type Data, type Department, type Role, type User } from "../../../lib/types";
import { Badge, Button, Card, ErrorBanner, Field, Input, Loading, PageHeader, Select, Table } from "../../ui";
import { ActionButton, RecordForm } from "../../forms";
import { toast } from "../../toast";
import { EmptyState } from "../dashboard/components";

const pageSize = 25;

const createSchema = z.object({
  full_name: z.string().trim().min(1, "Enter a name."),
  email: z.email("Enter a valid email address."),
  role: z.enum(roles),
  // Empty means no department.
  department_id: z.string(),
  password: z.string().min(8, "Use at least 8 characters."),
});
type CreateValues = z.infer<typeof createSchema>;

function CreateUserForm({ assignable, onDone }: { assignable: Role[]; onDone: () => void }) {
  const departments = useList<Department>("/departments").data ?? [];
  const queryClient = useQueryClient();
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<CreateValues>({ resolver: zodResolver(createSchema), defaultValues: { role: "faculty", department_id: "" } });
  const create = useMutation({
    mutationFn: ({ department_id, ...values }: CreateValues) =>
      api<Data<User>>("/users", { method: "POST", body: { ...values, ...(department_id ? { department_id: Number(department_id) } : {}) } }),
    onSuccess: () => {
      toast("User created.");
      queryClient.invalidateQueries({ queryKey: ["users"] });
      onDone();
    },
  });

  return (
    <Card className="mb-6 p-5">
      <h2 className="mb-4 text-base font-semibold text-slate-900">New user</h2>
      <form onSubmit={handleSubmit((values) => create.mutate(values))} noValidate className="grid gap-4 sm:grid-cols-2">
        {create.error ? (
          <div className="sm:col-span-2">
            <ErrorBanner message={errorMessage(create.error)} />
          </div>
        ) : null}
        <Field label="Full name" htmlFor="full_name" error={errors.full_name?.message}>
          <Input id="full_name" aria-invalid={!!errors.full_name} {...register("full_name")} />
        </Field>
        <Field label="Email" htmlFor="new-email" error={errors.email?.message}>
          <Input id="new-email" type="email" autoComplete="off" aria-invalid={!!errors.email} {...register("email")} />
        </Field>
        <Field label="Role" htmlFor="role" error={errors.role?.message}>
          <Select id="role" {...register("role")}>
            {assignable.map((role) => (
              <option key={role} value={role}>
                {roleLabels[role]}
              </option>
            ))}
          </Select>
        </Field>
        {departments.length > 0 ? (
          <Field label="Department" htmlFor="department_id">
            <Select id="department_id" {...register("department_id")}>
              <option value="">None</option>
              {departments.map((department) => (
                <option key={department.id} value={department.id}>
                  {department.name}
                </option>
              ))}
            </Select>
          </Field>
        ) : null}
        <Field label="Initial password" htmlFor="new-password" error={errors.password?.message} hint="Share it with the user privately.">
          <Input id="new-password" type="password" autoComplete="new-password" aria-invalid={!!errors.password} {...register("password")} />
        </Field>
        <div className="flex gap-2 sm:col-span-2">
          <Button type="submit" disabled={create.isPending}>
            {create.isPending ? "Creating…" : "Create user"}
          </Button>
          <Button type="button" variant="secondary" onClick={onDone}>
            Cancel
          </Button>
        </div>
      </form>
    </Card>
  );
}

export default function UsersPage() {
  const session = useSession();
  const [search, setSearch] = useState("");
  const [role, setRole] = useState<Role | "">("");
  const [offset, setOffset] = useState(0);
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<{ user: User; password: boolean } | null>(null);
  const departments = useList<Department>("/departments").data ?? [];

  // Creating and deactivating need the same roles; the API enforces both.
  const canAdminister = hasRole(session.data?.role, userCreatorRoles);
  const manageable = manageableRoles(session.data?.role);

  const params = new URLSearchParams({ limit: String(pageSize), offset: String(offset) });
  if (search.trim()) params.set("q", search.trim());
  if (role) params.set("role", role);

  const users = useQuery({
    queryKey: ["users", search.trim(), role, offset],
    queryFn: () => api<Data<User[]>>(`/users?${params}`).then((b) => b.data ?? []),
    placeholderData: (previous) => previous,
  });

  return (
    <>
      <PageHeader
        eyebrow="Administration"
        title="Users"
        description="Accounts that can sign in to CampusFlow."
        action={canAdminister && !creating ? <Button onClick={() => setCreating(true)}>New user</Button> : null}
      />
      {canAdminister && creating ? <CreateUserForm assignable={manageable} onDone={() => setCreating(false)} /> : null}
      {editing && !editing.password ? (
        <RecordForm
          key={`edit-${editing.user.id}`}
          title={`Edit ${editing.user.email}`}
          fields={[
            { name: "full_name", label: "Full name" },
            { name: "role", label: "Role", type: "select", options: manageable.map((item) => ({ value: item, label: roleLabels[item] })) },
            { name: "department_id", label: "Department", type: "select", numeric: true, optional: true, options: departments.map((item) => ({ value: item.id, label: item.name })) },
          ]}
          initial={editing.user}
          submit={(body) => ({ path: `/users/${editing.user.id}`, method: "PATCH", body })}
          onDone={() => setEditing(null)}
          onCancel={() => setEditing(null)}
        />
      ) : null}
      {editing?.password ? (
        <RecordForm
          key={`password-${editing.user.id}`}
          title={`New password for ${editing.user.email}`}
          submitLabel="Set password"
          fields={[{ name: "password", label: "New password", type: "password", hint: "At least 8 characters. Their sessions end." }]}
          submit={(body) => ({ path: `/users/${editing.user.id}/password`, body })}
          onDone={() => setEditing(null)}
          onCancel={() => setEditing(null)}
        />
      ) : null}

      <div className="mb-4 flex flex-col gap-3 sm:flex-row">
        <div className="sm:w-72">
          <label htmlFor="search" className="sr-only">
            Search users
          </label>
          <Input
            id="search"
            type="search"
            placeholder="Search name or email"
            value={search}
            onChange={(event) => {
              setSearch(event.target.value);
              setOffset(0);
            }}
          />
        </div>
        <div className="sm:w-56">
          <label htmlFor="role-filter" className="sr-only">
            Filter by role
          </label>
          <Select
            id="role-filter"
            value={role}
            onChange={(event) => {
              setRole(event.target.value as Role | "");
              setOffset(0);
            }}
          >
            <option value="">All roles</option>
            {roles.map((item) => (
              <option key={item} value={item}>
                {roleLabels[item]}
              </option>
            ))}
          </Select>
        </div>
      </div>


      {users.isPending ? (
        <Loading />
      ) : users.error ? (
        <ErrorBanner message={errorMessage(users.error)} />
      ) : users.data.length === 0 ? (
        <EmptyState title="No users found." description={search || role ? "Try a different search or role." : "Accounts appear here once they are created."} />
      ) : (
        <>
          <Table head={["Name", "Role", "Status", ""]}>
            {users.data.map((user) => (
              <tr key={user.id} className="hover:bg-slate-50">
                <td className="px-5 py-4">
                  <p className="font-medium text-slate-900">{user.full_name}</p>
                  <p className="break-all text-xs text-slate-500">{user.email}</p>
                </td>
                <td className="px-5 py-4 text-slate-600">{roleLabels[user.role] ?? user.role}</td>
                <td className="px-5 py-4">{user.active ? <Badge tone="green">Active</Badge> : <Badge tone="gray">Deactivated</Badge>}</td>
                <td className="px-5 py-4 text-right">
                  {user.id !== session.data?.user_id && manageable.includes(user.role) ? (
                    <div className="flex flex-wrap items-start justify-end gap-2">
                      <Button variant="secondary" onClick={() => setEditing({ user, password: false })}>
                        Edit
                      </Button>
                      {canAdminister ? (
                        <>
                          <Button variant="secondary" onClick={() => setEditing({ user, password: true })}>
                            Password
                          </Button>
                          {user.active ? (
                            <ActionButton
                              danger
                              confirm={`Deactivate ${user.full_name}? They will no longer be able to sign in.`}
                              change={{ path: `/users/${user.id}/deactivate` }}
                            >
                              Deactivate
                            </ActionButton>
                          ) : (
                            <ActionButton
                              change={{
                                path: `/users/${user.id}`,
                                method: "PATCH",
                                body: { full_name: user.full_name, role: user.role, department_id: user.department_id ?? 0, active: true },
                              }}
                            >
                              Reactivate
                            </ActionButton>
                          )}
                        </>
                      ) : null}
                    </div>
                  ) : null}
                </td>
              </tr>
            ))}
          </Table>
          <div className="mt-4 flex items-center justify-between text-sm text-slate-500">
            <span>
              Showing {offset + 1}–{offset + users.data.length}
            </span>
            <div className="flex gap-2">
              <Button variant="secondary" disabled={offset === 0} onClick={() => setOffset(Math.max(0, offset - pageSize))}>
                Previous
              </Button>
              <Button variant="secondary" disabled={users.data.length < pageSize} onClick={() => setOffset(offset + pageSize)}>
                Next
              </Button>
            </div>
          </div>
        </>
      )}
    </>
  );
}
