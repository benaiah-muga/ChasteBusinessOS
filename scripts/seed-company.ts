/**
 * Seed Northstar Supply, a realistic industrial tools and safety distributor,
 * across the modules an operator would use. Demo only. Do not run this against
 * a production workspace.
 *
 * Every record and state change goes through the governed Go capability
 * pipeline with an owner acting as a human. The script requires a workspace
 * with no existing business records. A partial failure leaves a partial
 * workspace: do not retry against it, start with a fresh workspace instead.
 *
 * Usage:
 *   pnpm seed:company -- --org northstar-supply [--owner <user-uuid>]
 */
import { and, eq, sql } from "drizzle-orm";
import {
  getDb,
  memberships,
  organizations,
  rolePermissions,
  roles,
  userRoles,
  users,
} from "@chaste/db";
import { buildExecutor, buildRegistry } from "./lib/go-driver";

const DAY = 86_400_000;
const NOW = new Date();

type CapabilityOutput = Record<string, unknown>;

const CUSTOMERS = [
  { key: "brightline", name: "Brightline Fabrication Ltd", email: "accounts@brightline.example", phone: "+1 555 0101", preferredContactMethod: "email", doNotContact: false },
  { key: "kestrel", name: "Kestrel Mechanical Contractors", email: "finance@kestrelmech.example", phone: "+1 555 0102", preferredContactMethod: "email", doNotContact: false },
  { key: "harbor", name: "Harbor Point Construction", email: "ap@harborpoint.example", phone: "+1 555 0103", preferredContactMethod: "phone", doNotContact: false },
  { key: "summit", name: "Summit Electrical Works", email: "office@summitelectrical.example", phone: "+1 555 0104", preferredContactMethod: "email", doNotContact: false },
  { key: "meridian", name: "Meridian Field Services", email: "billing@meridianfield.example", phone: "+1 555 0105", preferredContactMethod: "email", doNotContact: false },
  { key: "cedar", name: "Cedar Ridge Builders", email: "accounts@cedarridge.example", phone: "+1 555 0106", preferredContactMethod: "phone", doNotContact: false },
  { key: "aster", name: "Aster Precision Components", email: "purchasing@asterprecision.example", phone: "+1 555 0107", preferredContactMethod: "email", doNotContact: false },
  { key: "pinewood", name: "Pinewood Facilities Group", email: "ap@pinewoodfacilities.example", phone: "+1 555 0108", preferredContactMethod: "email", doNotContact: true },
] as const;

const VENDORS = [
  { key: "apex", name: "Apex Fasteners & Abrasives", email: "orders@apexfasteners.example", paymentTermDays: 30 },
  { key: "greenline", name: "Greenline Safety Products", email: "sales@greenlinesafety.example", paymentTermDays: 30 },
  { key: "ironclad", name: "Ironclad Power Tools", email: "accounts@ironcladpower.example", paymentTermDays: 30 },
  { key: "cascade", name: "Cascade Packaging Co", email: "orders@cascadepackaging.example", paymentTermDays: 7 },
] as const;

const ITEMS = [
  { sku: "SAFE-HARD-HAT", name: "Hi-Vis Hard Hat", kind: "goods", unitLabel: "each", salePriceMinor: 3_299, reorderPointThousandths: 20_000, openingThousandths: 180_000, tags: ["safety", "ppe", "head"], barcode: "890000000001" },
  { sku: "SAFE-GLOVES-L5", name: "Cut-Resistant Gloves Level 5", kind: "goods", unitLabel: "pair", salePriceMinor: 1_649, reorderPointThousandths: 50_000, openingThousandths: 300_000, tags: ["safety", "ppe", "hand"], barcode: "890000000002" },
  { sku: "SAFE-VEST-HV", name: "Hi-Vis Safety Vest", kind: "goods", unitLabel: "each", salePriceMinor: 1_899, reorderPointThousandths: 30_000, openingThousandths: 160_000, tags: ["safety", "ppe", "visibility"], barcode: "890000000003" },
  { sku: "TOOL-DRILL-20V", name: "20V Cordless Drill Kit", kind: "goods", unitLabel: "kit", salePriceMinor: 21_900, reorderPointThousandths: 8_000, openingThousandths: 36_000, tags: ["tools", "power"], barcode: "890000000004" },
  { sku: "TOOL-TORQUE-HALF", name: "1/2-inch Torque Wrench", kind: "goods", unitLabel: "each", salePriceMinor: 14_500, reorderPointThousandths: 8_000, openingThousandths: 28_000, tags: ["tools", "hand"], barcode: "890000000005" },
  { sku: "CONS-ANCHOR-M12", name: "M12 Structural Anchor Pack (20)", kind: "goods", unitLabel: "pack", salePriceMinor: 4_250, reorderPointThousandths: 20_000, openingThousandths: 420_000, tags: ["fasteners", "consumables"], barcode: "890000000006" },
  { sku: "SAFE-RESPIRATOR-P2", name: "P2 Respirator Mask (10 pack)", kind: "goods", unitLabel: "pack", salePriceMinor: 3_499, reorderPointThousandths: 15_000, openingThousandths: 8_000, tags: ["safety", "ppe", "respiratory"], barcode: "890000000007" },
  { sku: "SAFE-KIT-01", name: "Contractor Safety Starter Kit", kind: "goods", unitLabel: "kit", salePriceMinor: 6_999, reorderPointThousandths: 10_000, openingThousandths: 0, tags: ["safety", "ppe", "kit"], barcode: "890000000008" },
  { sku: "SVC-SAFETY-AUDIT", name: "On-site Safety Audit", kind: "service", unitLabel: "visit", salePriceMinor: 95_000, reorderPointThousandths: 0, openingThousandths: 0, tags: ["services", "safety"] },
  { sku: "SVC-SUPERVISOR-TRAIN", name: "Supervisor Safety Training", kind: "service", unitLabel: "session", salePriceMinor: 47_500, reorderPointThousandths: 0, openingThousandths: 0, tags: ["services", "safety", "training"] },
] as const;

const EMPLOYEES = [
  { key: "maya", name: "Maya Chen", email: "maya.chen@northstar.example", title: "Warehouse Manager", monthlySalaryMinor: 520_000, taxRateBps: 1_200, annualLeaveDays: 21 },
  { key: "daniel", name: "Daniel Okafor", email: "daniel.okafor@northstar.example", title: "Outside Sales Representative", monthlySalaryMinor: 420_000, taxRateBps: 1_200, annualLeaveDays: 21 },
  { key: "priya", name: "Priya Nair", email: "priya.nair@northstar.example", title: "AR and Credit Analyst", monthlySalaryMinor: 460_000, taxRateBps: 1_200, annualLeaveDays: 21 },
  { key: "lucas", name: "Lucas Ferreira", email: "lucas.ferreira@northstar.example", title: "Field Service Technician", monthlySalaryMinor: 380_000, taxRateBps: 1_000, annualLeaveDays: 18 },
  { key: "amara", name: "Amara Mensah", email: "amara.mensah@northstar.example", title: "Customer Support Lead", monthlySalaryMinor: 410_000, taxRateBps: 1_200, annualLeaveDays: 21 },
  { key: "ethan", name: "Ethan Brooks", email: "ethan.brooks@northstar.example", title: "Warehouse Associate", monthlySalaryMinor: 320_000, taxRateBps: 1_000, annualLeaveDays: 18 },
] as const;

const REQUIRED_MODULES = [
  "accounting", "crm", "documents", "hr", "inventory", "manufacturing", "marketing",
  "operations", "pos", "projects", "purchasing", "routines", "sales", "support",
] as const;

function isoInDays(days: number): string {
  return new Date(NOW.getTime() + days * DAY).toISOString();
}

function dateInDays(days: number): string {
  return isoInDays(days).slice(0, 10);
}

function option(name: string): string | undefined {
  const index = process.argv.indexOf(`--${name}`);
  return index === -1 ? undefined : process.argv[index + 1];
}

function record(value: unknown): CapabilityOutput {
  if (value === null || typeof value !== "object" || Array.isArray(value)) {
    throw new Error("capability returned a non-object data payload");
  }
  return value as CapabilityOutput;
}

function requiredString(data: CapabilityOutput, key: string): string {
  const value = data[key];
  if (typeof value !== "string" || value.length === 0) {
    throw new Error(`capability output is missing ${key}`);
  }
  return value;
}

function requiredNumber(data: CapabilityOutput, key: string): number {
  const value = data[key];
  if (typeof value !== "number" || !Number.isFinite(value)) {
    throw new Error(`capability output is missing ${key}`);
  }
  return value;
}

function saleLine(description: string, quantityUnits: number, unitPriceMinor: number, sku?: string) {
  return {
    description,
    quantity: Math.round(quantityUnits * 1000),
    unitPriceMinor,
    taxMinor: 0,
    ...(sku ? { sku } : {}),
  };
}

function invoiceLine(description: string, quantityUnits: number, unitPriceMinor: number) {
  return {
    description,
    quantity: Math.round(quantityUnits * 1000),
    unitPriceMinor,
    taxMinor: 0,
  };
}

async function main(): Promise<void> {
  const db = getDb().db;
  const selector = option("org") ?? process.env.SEED_COMPANY_ORG;
  if (!selector) {
    throw new Error("Pass --org <slug-or-uuid> or set SEED_COMPANY_ORG.");
  }
  const [org] = await db
    .select({
      id: organizations.id,
      name: organizations.name,
      slug: organizations.slug,
      enabledModules: organizations.enabledModules,
    })
    .from(organizations)
    .where(
      /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(selector)
        ? eq(organizations.id, selector)
        : eq(organizations.slug, selector),
    )
    .limit(1);
  if (!org) throw new Error(`workspace not found: ${selector}`);

  const enabled = org.enabledModules as string[] | null;
  if (enabled !== null) {
    const missing = REQUIRED_MODULES.filter((module) => !enabled.includes(module));
    if (missing.length > 0) {
      throw new Error(`enable every module first; missing: ${missing.join(", ")}`);
    }
  }

  const existing = await db.execute(sql`
    SELECT
      (SELECT count(*)::int FROM customers WHERE org_id = ${org.id}::uuid) AS customers,
      (SELECT count(*)::int FROM vendors WHERE org_id = ${org.id}::uuid) AS vendors,
      (SELECT count(*)::int FROM items WHERE org_id = ${org.id}::uuid) AS items,
      (SELECT count(*)::int FROM deals WHERE org_id = ${org.id}::uuid) AS deals,
      (SELECT count(*)::int FROM tasks WHERE org_id = ${org.id}::uuid) AS tasks,
      (SELECT count(*)::int FROM sales_orders WHERE org_id = ${org.id}::uuid) AS sales_orders,
      (SELECT count(*)::int FROM invoices WHERE org_id = ${org.id}::uuid) AS invoices,
      (SELECT count(*)::int FROM purchase_orders WHERE org_id = ${org.id}::uuid) AS purchase_orders,
      (SELECT count(*)::int FROM employees WHERE org_id = ${org.id}::uuid) AS employees,
      (SELECT count(*)::int FROM leave_requests WHERE org_id = ${org.id}::uuid) AS leave_requests,
      (SELECT count(*)::int FROM projects WHERE org_id = ${org.id}::uuid) AS projects,
      (SELECT count(*)::int FROM project_tasks WHERE org_id = ${org.id}::uuid) AS project_tasks,
      (SELECT count(*)::int FROM support_conversations WHERE org_id = ${org.id}::uuid) AS support_conversations,
      (SELECT count(*)::int FROM support_messages WHERE org_id = ${org.id}::uuid) AS support_messages,
      (SELECT count(*)::int FROM marketing_segments WHERE org_id = ${org.id}::uuid) AS marketing_segments,
      (SELECT count(*)::int FROM marketing_campaigns WHERE org_id = ${org.id}::uuid) AS marketing_campaigns,
      (SELECT count(*)::int FROM documents WHERE org_id = ${org.id}::uuid) AS documents,
      (SELECT count(*)::int FROM pos_sessions WHERE org_id = ${org.id}::uuid) AS pos_sessions,
      (SELECT count(*)::int FROM work_orders WHERE org_id = ${org.id}::uuid) AS work_orders,
      (SELECT count(*)::int FROM routines WHERE org_id = ${org.id}::uuid) AS routines,
      (SELECT count(*)::int FROM operational_records WHERE org_id = ${org.id}::uuid) AS operational_records
  `);
  const existingRows = (Array.isArray(existing)
    ? existing
    : ((existing as unknown as { rows?: unknown[] }).rows ?? [])) as Array<Record<string, unknown>>;
  const populated = Object.entries(existingRows[0] ?? {}).filter(([, value]) => Number(value) > 0).map(([table]) => table);
  if (populated.length > 0) {
    throw new Error(`${org.name} already has business records (${populated.join(", ")}); use a fresh workspace.`);
  }

  const requestedOwner = option("owner");
  const ownerScope = requestedOwner
    ? and(eq(memberships.orgId, org.id), eq(memberships.userId, requestedOwner))
    : eq(memberships.orgId, org.id);
  const [owner] = await db
    .select({ id: users.id, email: users.email })
    .from(memberships)
    .innerJoin(users, eq(users.id, memberships.userId))
    .innerJoin(userRoles, and(eq(userRoles.userId, users.id), eq(userRoles.orgId, org.id)))
    .innerJoin(roles, and(eq(roles.id, userRoles.roleId), eq(roles.orgId, org.id)))
    .innerJoin(rolePermissions, and(eq(rolePermissions.roleId, roles.id), eq(rolePermissions.orgId, org.id)))
    .where(and(ownerScope, eq(rolePermissions.permissionKey, "*")))
    .orderBy(memberships.createdAt)
    .limit(1);
  if (!owner) {
    throw new Error(
      requestedOwner
        ? `owner is not a member of ${org.name}: ${requestedOwner}`
        : `no workspace member with owner permissions was found for ${org.name}`,
    );
  }

  const executor = buildExecutor(db, buildRegistry(db));
  const ctx = {
    actor: {
      type: "human" as const,
      id: owner.id,
      orgId: org.id,
      permissions: new Set(["*"]),
    },
    now: NOW,
    services: {},
  };

  async function call(capabilityId: string, input: CapabilityOutput): Promise<CapabilityOutput> {
    let result = await executor.execute(capabilityId, ctx, input);
    if (result.pendingApproval) {
      const approvalId = result.pendingApproval.approvalId ?? result.approvalId;
      if (!approvalId) {
        throw new Error(`${capabilityId} was gated without an approval id`);
      }
      console.log(`  approval needed for ${capabilityId}; approving as workspace owner for demo data`);
      result = await executor.execute(capabilityId, ctx, input, { approvedApprovalId: approvalId });
    }
    if (!result.ok) {
      throw new Error(`${capabilityId} failed: ${result.error ?? "unknown error"}`);
    }
    return record(result.data);
  }

  console.log(`Seeding ${org.name} (${org.slug}) as ${owner.email}`);

  const customerIds = new Map<string, string>();
  for (const customer of CUSTOMERS) {
    const output = await call("crm.createCustomer", {
      name: customer.name,
      email: customer.email,
      phone: customer.phone,
      preferredContactMethod: customer.preferredContactMethod,
      doNotContact: customer.doNotContact,
    });
    customerIds.set(customer.key, requiredString(output, "customerId"));
  }
  console.log(`  CRM customers: ${customerIds.size}`);

  const vendorIds = new Map<string, string>();
  for (const vendor of VENDORS) {
    const output = await call("purchasing.createVendor", {
      name: vendor.name,
      email: vendor.email,
      paymentTermDays: vendor.paymentTermDays,
    });
    vendorIds.set(vendor.key, requiredString(output, "vendorId"));
  }
  console.log(`  suppliers: ${vendorIds.size}`);

  const mainLocations = await call("inventory.listLocations", {});
  const locationRows = Array.isArray(mainLocations.locations) ? (mainLocations.locations as unknown[]) : [];
  const mainLocation = locationRows.find((location) => {
    const row = record(location);
    return row.code === "MAIN";
  });
  if (!mainLocation) {
    await call("inventory.createLocation", { code: "MAIN", name: "Main warehouse" });
  }

  for (const item of ITEMS) {
    const output = await call("inventory.createItem", {
      sku: item.sku,
      name: item.name,
      kind: item.kind,
      unitLabel: item.unitLabel,
      salePriceMinor: item.salePriceMinor,
      reorderPointThousandths: item.reorderPointThousandths,
      tags: [...item.tags],
      ...("barcode" in item && item.barcode ? { barcode: item.barcode } : {}),
    });
    const itemId = requiredString(output, "itemId");
    if (item.openingThousandths > 0) {
      await call("inventory.adjustStock", {
        sku: item.sku,
        quantityDelta: item.openingThousandths,
        note: "Opening stock count before the December trading period.",
        lotCode: `OPEN-${item.sku}`,
        locationCode: "MAIN",
      });
    }
    console.log(`  item ${item.sku} ${itemId}`);
  }

  await call("manufacturing.defineBom", {
    assemblySku: "SAFE-KIT-01",
    expectedComponents: [],
    components: [
      { sku: "SAFE-HARD-HAT", quantityThousandths: 1_000, scrapPctThousandths: 0 },
      { sku: "SAFE-GLOVES-L5", quantityThousandths: 1_000, scrapPctThousandths: 0 },
      { sku: "SAFE-VEST-HV", quantityThousandths: 1_000, scrapPctThousandths: 0 },
    ],
  });
  const workOrder = await call("manufacturing.createWorkOrder", {
    assemblySku: "SAFE-KIT-01",
    plannedQtyThousandths: 30_000,
    yieldPctThousandths: 1_000_000,
    workCenter: "Assembly",
    note: "Build contractor starter kits from opening component stock.",
  });
  const workOrderId = requiredString(workOrder, "workOrderId");
  await call("manufacturing.releaseWorkOrder", { workOrderId });
  await call("manufacturing.completeWorkOrder", {
    workOrderId,
    quantityThousandths: 30_000,
    lotCode: "LOT-KIT-2026-12",
  });
  console.log("  manufacturing: 30 Contractor Safety Starter Kits built");

  const deals = [
    { key: "brightline", customer: "brightline", title: "Annual PPE and tooling program", valueMinor: 1_850_000, source: "Inbound call", stage: "proposal", note: "Includes hard hats, gloves, vests, drill kits, and quarterly safety audits." },
    { key: "kestrel", customer: "kestrel", title: "Field service expansion", valueMinor: 780_000, source: "Referral", stage: "negotiation", note: "Wants a single source for PPE and on-site safety training across four crews." },
    { key: "harbor", customer: "harbor", title: "Harbor Point safety rollout", valueMinor: 1_240_000, source: "Trade show", stage: "qualified", note: "Site walkthrough and first contractor kits requested for January." },
    { key: "pinewood", customer: "pinewood", title: "PPE standardization program", valueMinor: 610_000, source: "Outbound", stage: "proposal", note: "Facilities operator reviewing a standard kit list for three locations." },
    { key: "summit", customer: "summit", title: "Branch tool refresh", valueMinor: 320_000, source: "Existing customer", stage: "lead", note: "Early conversation about replacing older cordless drill kits." },
    { key: "cedar", customer: "cedar", title: "Winter tool restock", valueMinor: 450_000, source: "Existing customer", stage: "won", note: "Initial order delivered. Follow-up on recurring quarterly replenishment." },
    { key: "meridian", customer: "meridian", title: "Field service pilot", valueMinor: 240_000, source: "Partner", stage: "lost", lostReason: "Selected the incumbent supplier on price.", note: "Lost on price to the incumbent. Revisit after the Q1 service reviews." },
  ] as const;
  const dealIds = new Map<string, string>();
  for (const deal of deals) {
    const output = await call("crm.createDeal", {
      title: deal.title,
      customerId: customerIds.get(deal.customer),
      valueMinor: deal.valueMinor,
      source: deal.source,
      ownerUserId: owner.id,
      note: deal.note,
    });
    const dealId = requiredString(output, "dealId");
    dealIds.set(deal.key, dealId);
    if (deal.stage === "lost") {
      await call("crm.moveDealStage", { dealId, stage: deal.stage, lostReason: deal.lostReason });
    } else if (deal.stage !== "lead") {
      await call("crm.moveDealStage", { dealId, stage: deal.stage });
    }
  }
  const taskIds = new Map<string, string>();
  const tasks: Array<{ key: string; title: string; dueDays: number; refType?: string; refId?: string; note: string }> = [
    { key: "brightline-proposal", title: "Send Brightline the revised PPE proposal", dueDays: -3, refType: "deal", refId: dealIds.get("brightline"), note: "Include the updated delivery schedule for the safety audits." },
    { key: "harbor-walkthrough", title: "Confirm Harbor Point site walkthrough", dueDays: 4, refType: "customer", refId: customerIds.get("harbor"), note: "Site contact is scheduling Tuesday and Thursday mornings." },
    { key: "kestrel-quote", title: "Follow up with Kestrel on the field-service quote", dueDays: 2, refType: "customer", refId: customerIds.get("kestrel"), note: "Confirm quantities and the on-site training date." },
    { key: "respirator-reorder", title: "Check P2 respirator reorder point with Greenline", dueDays: 5, note: "Current stock is below the reorder threshold." },
    { key: "cedar-restock", title: "Call Cedar Ridge about the winter tool restock", dueDays: -1, refType: "customer", refId: customerIds.get("cedar"), note: "Discussed recurring quarterly drill kit replenishment." },
  ];
  for (const task of tasks) {
    const taskInput: CapabilityOutput = {
      title: task.title,
      dueAt: isoInDays(task.dueDays),
      assigneeUserId: owner.id,
      note: task.note,
    };
    if (task.refType) taskInput.refType = task.refType;
    if (task.refId) taskInput.refId = task.refId;
    const output = await call("crm.createTask", taskInput);
    taskIds.set(task.key, requiredString(output, "taskId"));
  }
  const completedTask = taskIds.get("cedar-restock");
  if (completedTask) {
    await call("crm.completeTask", { taskId: completedTask });
  }
  console.log(`  CRM deals: ${dealIds.size}, tasks: ${taskIds.size}`);

  await call("accounting.createQuote", {
    customerId: customerIds.get("kestrel"),
    dealId: dealIds.get("kestrel"),
    memo: "Field service expansion: PPE and safety training package",
    expiresAt: isoInDays(21),
    lines: [
      saleLine("Hi-Vis Hard Hat", 30, 3_299, "SAFE-HARD-HAT"),
      saleLine("Cut-Resistant Gloves Level 5", 60, 1_649, "SAFE-GLOVES-L5"),
      saleLine("1/2-inch Torque Wrench", 25, 14_500, "TOOL-TORQUE-HALF"),
      saleLine("On-site Safety Audit", 1, 95_000, "SVC-SAFETY-AUDIT"),
    ],
  });

  const projectIds = new Map<string, string>();
  const projects = [
    {
      key: "harbor",
      name: "Harbor Point Safety Rollout",
      dueDays: 35,
      tasks: [
        { title: "Complete the site hazard assessment", dueDays: 5, priority: "high" },
        { title: "Schedule supervisor safety training", dueDays: 12, priority: "medium" },
        { title: "Deliver the first contractor safety kits", dueDays: 20, priority: "medium" },
      ],
    },
    {
      key: "brightline",
      name: "Brightline PPE Program Onboarding",
      dueDays: 45,
      tasks: [
        { title: "Collect worker sizing sheet", dueDays: 7, priority: "high" },
        { title: "Confirm the first delivery window", dueDays: 14, priority: "medium" },
      ],
    },
  ] as const;
  for (const project of projects) {
    const output = await call("projects.createProject", {
      name: project.name,
      dueAt: isoInDays(project.dueDays),
    });
    const projectId = requiredString(output, "projectId");
    projectIds.set(project.key, projectId);
    for (const task of project.tasks) {
      await call("projects.createTask", {
        projectId,
        title: task.title,
        assigneeUserId: owner.id,
        dueAt: isoInDays(task.dueDays),
        priority: task.priority,
      });
    }
  }
  console.log(`  projects: ${projectIds.size}`);

  const employeeIds = new Map<string, string>();
  for (const employee of EMPLOYEES) {
    const output = await call("hr.hireEmployee", {
      name: employee.name,
      email: employee.email,
      title: employee.title,
      monthlySalaryMinor: employee.monthlySalaryMinor,
      taxRateBps: employee.taxRateBps,
      annualLeaveDays: employee.annualLeaveDays,
    });
    employeeIds.set(employee.key, requiredString(output, "employeeId"));
  }
  const mayaLeave = await call("hr.requestLeave", {
    employeeId: employeeIds.get("maya"),
    kind: "annual",
    startDate: dateInDays(5),
    endDate: dateInDays(7),
  });
  await call("hr.decideLeave", {
    requestId: requiredString(mayaLeave, "requestId"),
    approve: true,
    comment: "Approved. Cover the receiving desk with Ethan while away.",
  });
  await call("hr.requestLeave", {
    employeeId: employeeIds.get("daniel"),
    kind: "annual",
    startDate: dateInDays(8),
    endDate: dateInDays(9),
  });
  const lucas = employeeIds.get("lucas");
  if (lucas) {
    await call("hr.logTime", {
      employeeId: lucas,
      workDate: dateInDays(-1),
      minutes: 480,
      note: "Harbor Point site assessment and PPE measurements.",
    });
  }
  console.log(`  people: ${employeeIds.size}`);

  const commercialOrders = [
    {
      key: "brightline",
      customer: "brightline",
      note: "December PPE and tooling replenishment. Partial payment received.",
      lines: [
        saleLine("20V Cordless Drill Kit", 6, 21_900, "TOOL-DRILL-20V"),
        saleLine("1/2-inch Torque Wrench", 10, 14_500, "TOOL-TORQUE-HALF"),
        saleLine("Hi-Vis Hard Hat", 24, 3_299, "SAFE-HARD-HAT"),
        saleLine("Cut-Resistant Gloves Level 5", 48, 1_649, "SAFE-GLOVES-L5"),
        saleLine("Hi-Vis Safety Vest", 20, 1_899, "SAFE-VEST-HV"),
      ],
      partialPaymentMinor: 150_000,
    },
    {
      key: "harbor",
      customer: "harbor",
      note: "Harbor Point safety rollout initial stock.",
      lines: [
        saleLine("M12 Structural Anchor Pack (20)", 40, 4_250, "CONS-ANCHOR-M12"),
        saleLine("Hi-Vis Safety Vest", 16, 1_899, "SAFE-VEST-HV"),
        saleLine("Hi-Vis Hard Hat", 12, 3_299, "SAFE-HARD-HAT"),
        saleLine("1/2-inch Torque Wrench", 4, 14_500, "TOOL-TORQUE-HALF"),
      ],
    },
    {
      key: "summit",
      customer: "summit",
      note: "Glove replenishment and two on-site safety audits. Paid by bank transfer.",
      lines: [
        saleLine("Cut-Resistant Gloves Level 5", 24, 1_649, "SAFE-GLOVES-L5"),
        saleLine("On-site Safety Audit", 2, 95_000, "SVC-SAFETY-AUDIT"),
      ],
      fullPayment: true,
    },
    {
      key: "meridian-service",
      customer: "meridian",
      note: "Quarterly on-site safety audit and supervisor training.",
      lines: [
        saleLine("On-site Safety Audit", 1, 95_000, "SVC-SAFETY-AUDIT"),
        saleLine("Supervisor Safety Training", 2, 47_500, "SVC-SUPERVISOR-TRAIN"),
      ],
    },
  ] as const;
  const deliveredInvoices = new Map<string, { invoiceNumber: number; invoiceTotalMinor: number; invoiceId: string }>();
  for (const order of commercialOrders) {
    const created = await call("sales.createOrder", {
      customerId: customerIds.get(order.customer),
      note: order.note,
      lines: order.lines,
    });
    const orderId = requiredString(created, "orderId");
    await call("sales.confirmOrder", { orderId });
    const delivered = await call("sales.deliverOrder", { orderId });
    deliveredInvoices.set(order.key, {
      invoiceId: requiredString(delivered, "invoiceId"),
      invoiceNumber: requiredNumber(delivered, "invoiceNumber"),
      invoiceTotalMinor: requiredNumber(delivered, "invoiceTotalMinor"),
    });
    if ("partialPaymentMinor" in order && order.partialPaymentMinor) {
      await call("accounting.recordPayment", {
        invoiceNumber: deliveredInvoices.get(order.key)!.invoiceNumber,
        amountMinor: order.partialPaymentMinor,
        method: "bank_transfer",
      });
    }
    if ("fullPayment" in order && order.fullPayment) {
      await call("accounting.recordPayment", {
        invoiceNumber: deliveredInvoices.get(order.key)!.invoiceNumber,
        amountMinor: deliveredInvoices.get(order.key)!.invoiceTotalMinor,
        method: "bank_transfer",
      });
    }
  }
  await call("accounting.createInvoice", {
    customerId: customerIds.get("kestrel"),
    memo: "On-site safety engagement carried over from the prior billing period.",
    dueAt: isoInDays(-75),
    lines: [
      invoiceLine("On-site Safety Audit", 1, 95_000),
      invoiceLine("Supervisor Safety Training", 1, 47_500),
    ],
  });
  await call("accounting.createInvoice", {
    customerId: customerIds.get("brightline"),
    memo: "Annual safety program review and supervisor training, payment terms net 30.",
    dueAt: isoInDays(-42),
    lines: [
      invoiceLine("On-site Safety Audit", 1, 95_000),
      invoiceLine("Supervisor Safety Training", 2, 47_500),
    ],
  });
  console.log(`  delivered sales orders: ${deliveredInvoices.size}`);

  const posSession = await call("pos.openSession", { register: "front-counter", openingFloatMinor: 20_000 });
  const sessionId = requiredString(posSession, "sessionId");
  await call("pos.completeSale", {
    sessionId,
    method: "cash",
    cashReceivedMinor: 10_000,
    lines: [
      saleLine("Hi-Vis Hard Hat", 2, 3_299, "SAFE-HARD-HAT"),
      saleLine("Hi-Vis Safety Vest", 1, 1_899, "SAFE-VEST-HV"),
    ],
  });
  await call("pos.completeSale", {
    sessionId,
    method: "card",
    lines: [
      saleLine("20V Cordless Drill Kit", 1, 21_900, "TOOL-DRILL-20V"),
      saleLine("Cut-Resistant Gloves Level 5", 4, 1_649, "SAFE-GLOVES-L5"),
    ],
  });
  console.log("  POS: front-counter shift open with two completed sales");

  const greenlinePo = await call("purchasing.createPurchaseOrder", {
    vendorId: vendorIds.get("greenline"),
    memo: "December replenishment for safety consumables.",
    promisedAt: isoInDays(5),
    lines: [
      { description: "Hi-Vis Hard Hat", quantity: 80_000, unitPriceMinor: 1_950, expenseAccountCode: "5000", sku: "SAFE-HARD-HAT" },
      { description: "Cut-Resistant Gloves Level 5", quantity: 150_000, unitPriceMinor: 690, expenseAccountCode: "5000", sku: "SAFE-GLOVES-L5" },
      { description: "Hi-Vis Safety Vest", quantity: 80_000, unitPriceMinor: 980, expenseAccountCode: "5000", sku: "SAFE-VEST-HV" },
    ],
  });
  const greenlinePoNumber = requiredNumber(greenlinePo, "poNumber");
  await call("purchasing.receiveGoods", {
    poNumber: greenlinePoNumber,
    lines: [
      { lineNumber: 1, quantity: 80_000, rejected: 0 },
      { lineNumber: 2, quantity: 150_000, rejected: 0 },
      { lineNumber: 3, quantity: 80_000, rejected: 0 },
    ],
    note: "All quantities received and checked against the packing slip.",
  });
  await call("purchasing.createPurchaseOrder", {
    vendorId: vendorIds.get("apex"),
    memo: "Structural anchors and torque wrenches for contractor demand.",
    promisedAt: isoInDays(-5),
    lines: [
      { description: "1/2-inch Torque Wrench", quantity: 40_000, unitPriceMinor: 9_300, expenseAccountCode: "5000", sku: "TOOL-TORQUE-HALF" },
      { description: "M12 Structural Anchor Pack (20)", quantity: 160_000, unitPriceMinor: 2_400, expenseAccountCode: "5000", sku: "CONS-ANCHOR-M12" },
    ],
  });
  const cascadeBill = await call("purchasing.createBill", {
    vendorId: vendorIds.get("cascade"),
    vendorRef: "CP-10482",
    memo: "Pallet wrap, labels, and shipping supplies for December shipments.",
    lines: [
      { description: "Pallet wrap and shipping supplies", quantity: 1_000, unitPriceMinor: 48_500, expenseAccountCode: "6000", taxMinor: 0 },
    ],
  });
  const ironcladBill = await call("purchasing.createBill", {
    vendorId: vendorIds.get("ironclad"),
    vendorRef: "IP-2041",
    memo: "Battery and charger restock for the 20V drill program.",
    lines: [
      { description: "Replacement batteries and chargers", quantity: 1_000, unitPriceMinor: 154_000, expenseAccountCode: "5000", taxMinor: 0 },
    ],
  });
  await call("purchasing.payBill", {
    billNumber: requiredNumber(ironcladBill, "billNumber"),
    amountMinor: requiredNumber(ironcladBill, "totalMinor"),
    method: "bank_transfer",
  });
  console.log(`  purchasing: PO ${greenlinePoNumber} received, AP bill ${requiredNumber(cascadeBill, "billNumber")} open`);

  const kbArticles = [
    { title: "Returning damaged or incorrect items", category: "returns", body: "Keep the packaging and send photos of the damage and the packing slip within 24 hours of delivery. We will open a carrier claim and send replacement units once the claim is logged. Do not return damaged PPE to the driver without a return reference." },
    { title: "Delivery windows and freight", category: "shipping", body: "Local deliveries run Monday through Friday, 07:00 to 16:00. Orders placed before 14:00 are usually picked the same day. Freight surcharges apply only to LTL shipments and are shown separately on the invoice." },
    { title: "Net 30 contractor accounts", category: "billing", body: "Contractor accounts can apply for net 30 terms with a completed application, W-9, two trade references, and a certificate of insurance. New accounts start on card or prepay until the credit review is complete." },
  ];
  for (const article of kbArticles) {
    await call("support.createKbArticle", {
      title: article.title,
      body: article.body,
      category: article.category,
      isPublic: true,
    });
  }
  const cannedReplies = [
    { shortcut: "/damaged", title: "Damaged delivery", body: "Thanks for flagging this. Keep the packaging and send photos of the damage and the packing slip within 24 hours. We will open a carrier claim and send replacements once the claim is logged." },
    { shortcut: "/statement", title: "Account statement", body: "I can send the statement for your account. Please confirm the billing email and the date range you need." },
    { shortcut: "/net30", title: "Net 30 application", body: "Contractor accounts can apply for net 30 terms with a W-9, two trade references, and a certificate of insurance. New accounts start on card or prepay until the credit review is complete." },
  ];
  for (const reply of cannedReplies) {
    await call("support.createCannedResponse", reply);
  }

  const conversations = [
    {
      key: "harbor",
      customer: "harbor",
      subject: "Two safety vests arrived torn",
      priority: "urgent",
      category: "returns",
      slaDays: -1,
      messages: [
        { from: "customer", body: "Two of the vests in the Harbor Point delivery arrived torn at the shoulder seam. I have photos and the packing slip." },
        { from: "staff", body: "Thanks for sending this through. Please keep the packaging and send the photos within 24 hours so we can open the carrier claim." },
      ],
      escalate: "Carrier damage claim needs a person to approve replacement dispatch.",
    },
    {
      key: "brightline",
      customer: "brightline",
      subject: "Short shipment on the latest drill order",
      priority: "high",
      category: "shipping",
      slaDays: 1,
      messages: [
        { from: "customer", body: "The delivery this morning had five drill kits, but the packing list says six. Can you check before our crew leaves?" },
      ],
    },
    {
      key: "kestrel",
      customer: "kestrel",
      subject: "Field service rollout quote",
      priority: "normal",
      category: "sales",
      slaDays: 2,
      messages: [
        { from: "customer", body: "We need pricing for four field crews and an on-site safety audit before the end of the month." },
        { from: "staff", body: "I have asked Daniel to review the quantities and confirm the training date. We will send the consolidated quote shortly." },
      ],
    },
    {
      key: "summit",
      customer: "summit",
      subject: "Invoice copy for accounts payable",
      priority: "low",
      category: "billing",
      slaDays: 1,
      messages: [
        { from: "customer", body: "Can you send a copy of the December invoice to accounts@summit.example? Our AP team needs it for the payment run." },
        { from: "staff", body: "Sent. The invoice is attached to your billing email and the payment reference is on the remittance page." },
      ],
      resolve: true,
    },
    {
      key: "cedar",
      customer: "cedar",
      subject: "Net 30 application for a new branch",
      priority: "normal",
      category: "billing",
      slaDays: 3,
      messages: [
        { from: "customer", body: "We are opening a second branch in January and want to move it onto net 30 terms. What do you need from us?" },
      ],
    },
    {
      key: "aster",
      customer: "aster",
      subject: "Pallet damage on the afternoon delivery",
      priority: "high",
      category: "returns",
      slaDays: -2,
      messages: [
        { from: "customer", body: "The pallet wrap on the afternoon delivery was torn and two respirator packs were crushed. We have photos of the pallet at the dock." },
      ],
    },
  ] as const;
  for (const conversation of conversations) {
    const started = await call("support.startConversation", {
      customerId: customerIds.get(conversation.customer),
      subject: conversation.subject,
    });
    const conversationId = requiredString(started, "conversationId");
    await call("support.updateTicket", {
      conversationId,
      priority: conversation.priority,
      category: conversation.category,
      assigneeUserId: owner.id,
      slaDueAt: isoInDays(conversation.slaDays),
    });
    for (const message of conversation.messages) {
      await call("support.postMessage", {
        conversationId,
        body: message.body,
        from: message.from,
      });
    }
    if ("resolve" in conversation && conversation.resolve) {
      await call("support.resolveConversation", { conversationId });
    }
    if ("escalate" in conversation && conversation.escalate) {
      await call("support.escalateConversation", { conversationId, reason: conversation.escalate });
    }
  }
  await call("support.createTicket", {
    title: "Mobile scanner drops characters on long lot codes",
    description: "Warehouse staff using the mobile scanner see long lot codes lose characters when the field is exported. The receiving record is still saved correctly, but the printed label is wrong.",
    origin: "bug",
  });
  await call("support.createTicket", {
    title: "Include the PO number on the packing slip export",
    description: "Operations wants the PO number printed on the packing slip export so the receiving team can match paperwork without opening the purchasing workspace.",
    origin: "request",
  });
  console.log(`  support: ${conversations.length} conversations, ${kbArticles.length} articles, ${cannedReplies.length} quick replies`);

  const segmentOutput = await call("marketing.createSegment", {
    name: "High-value contractor accounts",
    minSpendMinor: 200_000,
  });
  await call("marketing.createSegment", {
    name: "All active accounts",
    minSpendMinor: 0,
  });
  await call("marketing.createCampaign", {
    segmentId: requiredString(segmentOutput, "segmentId"),
    name: "January PPE readiness",
    subject: "Start the year with compliant PPE",
    body: "Northstar Supply has your January PPE restock ready. Reply to this note and we will hold a delivery window for your crews.",
  });
  console.log("  marketing: two segments and one draft campaign");

  const folders = ["Policies", "Operations", "Sales", "Projects"];
  for (const folder of folders) {
    await call("documents.createFolder", { path: folder });
  }
  const documents = [
    {
      title: "Credit and collections policy",
      folder: "Policies",
      text: [
        "Northstar Supply Credit and Collections Policy",
        "Effective January 1, 2026",
        "",
        "1. Standard terms are net 30 for approved contractor accounts.",
        "2. Send a courtesy reminder on day 15 and a written notice on day 30.",
        "3. At 30 days past due, hold new orders until the account is brought current or a payment plan is approved by the owner.",
        "4. At 45 days past due, escalate to the owner and suspend new quotes.",
        "5. Any write-off, credit note above $500, or payment plan longer than 60 days requires owner approval.",
        "6. Record every promise to pay in the CRM task list with the promised date.",
      ].join("\n"),
    },
    {
      title: "Warehouse receiving and inspection procedure",
      folder: "Operations",
      text: [
        "Receiving checks every delivery against the purchase order and packing slip before stock is posted.",
        "Count accepted units, record rejected units with a reason, and photograph damage within 24 hours.",
        "Put accepted stock away in the main warehouse within one business day and record the lot code.",
        "Escalate any quantity or price mismatch to purchasing before creating a supplier bill.",
      ].join("\n"),
    },
    {
      title: "Contractor account application checklist",
      folder: "Sales",
      text: [
        "Collect the legal business name, W-9, primary contact, billing email, phone, two trade references, certificate of insurance, and estimated monthly volume.",
        "New accounts start on card or prepay. Grant net 30 only after the credit review is complete.",
        "For a multi-branch contractor, record each branch and the billing contact on the account note.",
      ].join("\n"),
    },
    {
      title: "Year-end freight surcharge notice",
      folder: "Policies",
      expiresAt: isoInDays(-1),
      text: "A temporary carrier fuel surcharge of 2.5 percent applied to LTL shipments between December 1 and December 15, 2026. The notice has expired and should not be quoted for new orders.",
    },
    {
      title: "Harbor Point Safety Rollout scope",
      folder: "Projects",
      refType: "project",
      refId: projectIds.get("harbor"),
      text: "Harbor Point will standardize PPE across three work crews. Scope includes a site hazard assessment, supervisor training, and 30 contractor safety starter kits delivered before the first January shift. The customer will confirm a delivery window after the walkthrough.",
    },
  ] as const;
  for (const document of documents) {
    const created = await call("documents.createDocument", {
      title: document.title,
      folder: document.folder,
      text: document.text,
      ...("expiresAt" in document && document.expiresAt ? { expiresAt: document.expiresAt } : {}),
      ...("refType" in document && document.refType ? { refType: document.refType } : {}),
      ...("refId" in document && document.refId ? { refId: document.refId } : {}),
    });
    await call("documents.parseDocument", { documentId: requiredString(created, "documentId") });
  }
  console.log(`  documents: ${documents.length} indexed in memory`);

  await call("operations.upsertRecord", {
    kind: "objective",
    stableKey: "objective:northstar-ar-cleanup-2026-q4",
    status: "open",
    title: "Reduce overdue receivables before the January close",
    summary: "Bring accounts more than 30 days past due below $1,500 while keeping the Harbor Point rollout on schedule.",
    ownerUserId: owner.id,
    details: {
      dueDate: isoInDays(30),
      policy: "Credit and collections policy",
      focusCustomers: ["Kestrel Mechanical Contractors", "Brightline Fabrication Ltd"],
    },
  });
  await call("operations.upsertRecord", {
    kind: "decision",
    stableKey: "decision:hold-orders-at-30-days",
    status: "approved",
    title: "Hold new orders once an account reaches 30 days past due",
    summary: "The owner confirmed the 30-day credit hold rule in the December operations review. Sales can release an order only after a written payment plan is approved.",
    authorityRef: "Credit and collections policy",
    ownerUserId: owner.id,
    details: { reviewedOn: dateInDays(-2), escalationOwner: owner.email },
  });

  await call("routines.create", {
    name: "Monday cash and receivables brief",
    prompt: "Build the Monday operations brief for Northstar Supply: overdue receivables, low stock, delayed purchase orders, and support conversations breaching SLA. Use a compact visual briefing and recommend the three most useful actions.",
    scheduleText: "Every Monday at 08:00",
    schedule: { kind: "weekly", atTime: "08:00", dayOfWeek: 1 },
    withWebhook: false,
  });

  const signals = await call("signals.list", {});
  const signalRows = Array.isArray(signals.signals) ? signals.signals : [];
  console.log(`Workspace ready with ${signalRows.length} active signal${signalRows.length === 1 ? "" : "s"}.`);
  console.log("Open Workmate and the module pages to exercise the company.");
}

main()
  .then(() => process.exit(0))
  .catch((error: unknown) => {
    console.error(error instanceof Error ? error.message : error);
    process.exit(1);
  });
