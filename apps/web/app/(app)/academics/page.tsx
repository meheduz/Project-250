"use client";

import { useState } from "react";
import { label, levels, sectionName } from "../../../lib/format";
import { useList } from "../../../lib/query";
import { useSession } from "../../../lib/session";
import { hasRole, reviewerRoles, schedulerRoles, type AcademicEvent, type Course, type Department, type Offering, type Program, type School, type Section, type Teacher, type Term } from "../../../lib/types";
import { Records } from "../../resource";
import { Students } from "./students";
import { PageHeader, Select } from "../../ui";

const tabs = ["Schools", "Departments", "Programs", "Courses", "Sections", "Terms", "Calendar", "Offerings", "Students"] as const;
type Tab = (typeof tabs)[number];

export default function AcademicsPage() {
  const role = useSession().data?.role;
  const admin = hasRole(role, reviewerRoles);
  const scheduler = hasRole(role, schedulerRoles);
  const [tab, setTab] = useState<Tab>("Departments");
  const [chosenTerm, setChosenTerm] = useState<number>();

  const schools = useList<School>("/schools").data ?? [];
  const departments = useList<Department>("/departments").data ?? [];
  const programs = useList<Program>("/programs").data ?? [];
  const courses = useList<Course>("/courses").data ?? [];
  const sections = useList<Section>("/sections").data ?? [];
  const terms = useList<Term>("/terms").data ?? [];
  const teachers = useList<Teacher>("/faculty", scheduler).data ?? [];
  const term = chosenTerm ?? terms[0]?.id;

  const departmentCode = (id: number) => departments.find((item) => item.id === id)?.code ?? id;
  const programCode = (id: number) => programs.find((item) => item.id === id)?.code ?? id;
  const departmentOptions = departments.map((item) => ({ value: item.id, label: `${item.code} — ${item.name}` }));
  const schoolCode = (id: number) => schools.find((item) => item.id === id)?.code ?? "—";
  const sectionLabel = (item: Section) => `${sectionName({ program_code: String(programCode(item.program_id)), section_name: item.name, session: item.session })}`;
  const manage = { canCreate: admin, canEdit: admin };

  return (
    <>
      <PageHeader eyebrow="Academics" title="Academic structure" description="Departments, what they teach, and who teaches it each term." />
      <div role="tablist" className="mb-6 flex flex-wrap gap-1.5">
        {tabs.filter((item) => item !== "Students" || scheduler).map((item) => (
          <button
            key={item}
            role="tab"
            aria-selected={tab === item}
            onClick={() => setTab(item)}
            className={`rounded-full px-4 py-1.5 text-sm font-bold ${tab === item ? "bg-indigo-100 text-indigo-700" : "bg-white text-slate-500 ring-1 ring-inset ring-slate-200 hover:text-slate-900"}`}
          >
            {item}
          </button>
        ))}
      </div>

      {tab === "Schools" ? (
        <Records<School>
          key={tab}
          noun="school"
          path="/schools"
          {...manage}
          removePath={admin ? (row) => `/schools/${row.id}` : undefined}
          emptyHint="Schools (or faculties) group departments."
          fields={[
            { name: "code", label: "Code" },
            { name: "name", label: "Name" },
          ]}
          columns={[
            { label: "Code", render: (row) => row.code },
            { label: "Name", render: (row) => row.name },
          ]}
        />
      ) : null}

      {tab === "Students" ? <Students canEdit={admin} sections={sections.map((item) => ({ value: item.id, label: `${sectionLabel(item)} · semester ${item.semester}` }))} /> : null}

      {tab === "Departments" ? (
        <Records<Department>
          key={tab}
          noun="department"
          path="/departments"
          {...manage}
          removePath={admin ? (row) => `/departments/${row.id}` : undefined}
          fields={[
            { name: "code", label: "Code" },
            { name: "name", label: "Name" },
            { name: "kind", label: "Type", type: "select", options: [{ value: "department", label: "Department" }, { value: "institute", label: "Institute" }] },
            { name: "school_id", label: "School", type: "select", numeric: true, optional: true, options: schools.map((item) => ({ value: item.id, label: item.name })) },
          ]}
          columns={[
            { label: "Code", render: (row) => row.code },
            { label: "Name", render: (row) => row.name },
            { label: "Type", render: (row) => label(row.kind) },
            { label: "School", render: (row) => schoolCode(row.school_id) },
          ]}
        />
      ) : null}

      {tab === "Programs" ? (
        <Records<Program>
          key={tab}
          noun="program"
          path="/programs"
          {...manage}
          removePath={admin ? (row) => `/programs/${row.id}` : undefined}
          emptyHint="Programs belong to a department."
          fields={[
            { name: "department_id", label: "Department", type: "select", numeric: true, options: departmentOptions },
            { name: "code", label: "Code" },
            { name: "name", label: "Name" },
            { name: "level", label: "Level", type: "select", options: levels },
            { name: "semesters", label: "Semesters", type: "number" },
          ]}
          columns={[
            { label: "Code", render: (row) => row.code },
            { label: "Name", render: (row) => row.name },
            { label: "Department", render: (row) => departmentCode(row.department_id) },
            { label: "Level", render: (row) => levels.find((item) => item.value === row.level)?.label ?? row.level },
            { label: "Semesters", render: (row) => row.semesters },
          ]}
        />
      ) : null}

      {tab === "Courses" ? (
        <Records<Course>
          key={tab}
          noun="course"
          path="/courses"
          {...manage}
          removePath={admin ? (row) => `/courses/${row.id}` : undefined}
          fields={[
            { name: "department_id", label: "Department", type: "select", numeric: true, options: departmentOptions },
            { name: "code", label: "Code" },
            { name: "title", label: "Title" },
            { name: "credits", label: "Credits", type: "number" },
            { name: "requires_lab", label: "Needs a laboratory", type: "checkbox" },
          ]}
          columns={[
            { label: "Code", render: (row) => row.code },
            { label: "Title", render: (row) => row.title },
            { label: "Department", render: (row) => departmentCode(row.department_id) },
            { label: "Credits", render: (row) => row.credits },
            { label: "Lab", render: (row) => (row.requires_lab ? "Yes" : "No") },
          ]}
        />
      ) : null}

      {tab === "Sections" ? (
        <Records<Section>
          key={tab}
          noun="section"
          path="/sections"
          {...manage}
          removePath={admin ? (row) => `/sections/${row.id}` : undefined}
          emptyHint="Sections belong to a program."
          fields={[
            { name: "program_id", label: "Program", type: "select", numeric: true, options: programs.map((item) => ({ value: item.id, label: `${item.code} — ${item.name}` })) },
            { name: "name", label: "Name" },
            { name: "session", label: "Admission session", optional: true, hint: "Such as 2024-25." },
            { name: "semester", label: "Semester", type: "number" },
            { name: "student_count", label: "Students", type: "number" },
          ]}
          columns={[
            { label: "Program", render: (row) => programCode(row.program_id) },
            { label: "Section", render: (row) => row.name },
            { label: "Session", render: (row) => row.session || "—" },
            { label: "Semester", render: (row) => row.semester },
            { label: "Students", render: (row) => row.student_count },
          ]}
        />
      ) : null}

      {tab === "Terms" ? (
        <Records<Term>
          key={tab}
          noun="term"
          path="/terms"
          {...manage}
          removePath={admin ? (row) => `/terms/${row.id}` : undefined}
          fields={[
            { name: "name", label: "Name" },
            { name: "starts_on", label: "Starts on", type: "date" },
            { name: "ends_on", label: "Ends on", type: "date" },
          ]}
          columns={[
            { label: "Number", render: (row) => row.id },
            { label: "Name", render: (row) => row.name },
            { label: "Starts", render: (row) => row.starts_on },
            { label: "Ends", render: (row) => row.ends_on },
          ]}
        />
      ) : null}

      {tab === "Calendar" || tab === "Offerings" ? (
        terms.length === 0 ? (
          <p className="text-sm text-slate-500">Add a term first.</p>
        ) : (
          <>
            <div className="mb-4 w-64">
              <label htmlFor="term" className="mb-1.5 block text-sm font-medium text-slate-700">
                Term
              </label>
              <Select id="term" value={term} onChange={(event) => setChosenTerm(Number(event.target.value))}>
                {terms.map((item) => (
                  <option key={item.id} value={item.id}>
                    {item.name}
                  </option>
                ))}
              </Select>
            </div>
            {tab === "Calendar" ? (
              <Records<AcademicEvent>
                key={`events-${term}`}
                noun="event"
                path={`/terms/${term}/events`}
                canCreate={admin}
                removePath={admin ? (row) => `/events/${row.id}` : undefined}
                fields={[
                  { name: "name", label: "Name" },
                  {
                    name: "kind",
                    label: "Kind",
                    type: "select",
                    options: [
                      { value: "holiday", label: "Holiday" },
                      { value: "deadline", label: "Deadline" },
                      { value: "exam_period", label: "Exam period" },
                      { value: "event", label: "Event" },
                    ],
                  },
                  { name: "date", label: "Date", type: "date", hint: "Must be inside the term." },
                ]}
                columns={[
                  { label: "Date", render: (row) => row.date },
                  { label: "Name", render: (row) => row.name },
                  { label: "Kind", render: (row) => label(row.kind) },
                ]}
              />
            ) : (
              <Records<Offering>
                key={`offerings-${term}`}
                noun="offering"
                path="/offerings"
                listPath={`/offerings?term_id=${term}`}
                canCreate={scheduler}
                removePath={scheduler ? (row) => `/offerings/${row.id}` : undefined}
                emptyHint="An offering is a course taught to a section by a teacher in this term."
                fields={[
                  { name: "term_id", label: "Term", type: "select", numeric: true, options: terms.map((item) => ({ value: item.id, label: item.name })) },
                  { name: "course_id", label: "Course", type: "select", numeric: true, options: courses.map((item) => ({ value: item.id, label: `${item.code} — ${item.title}` })) },
                  { name: "section_id", label: "Section", type: "select", numeric: true, options: sections.map((item) => ({ value: item.id, label: sectionLabel(item) })) },
                  { name: "faculty_id", label: "Teacher", type: "select", options: teachers.map((item) => ({ value: item.id, label: item.full_name })) },
                  { name: "weekly_sessions", label: "Sessions a week", type: "number", hint: "1 to 7, each on a different day." },
                ]}
                columns={[
                  { label: "Course", render: (row) => `${row.course_code} — ${row.course_title}` },
                  { label: "Section", render: sectionName },
                  { label: "Teacher", render: (row) => row.faculty_name },
                  { label: "Sessions", render: (row) => row.weekly_sessions },
                ]}
              />
            )}
          </>
        )
      ) : null}
    </>
  );
}
