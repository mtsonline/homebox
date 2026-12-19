import { describe, expect, test } from "vitest";
import { factories } from "../factories";
import type { UserClient } from "../../user";

async function setInventory(client: UserClient, on: boolean) {
  const { data: self } = await client.user.self();
  const gid = self.item.defaultGroupId;
  const { data: g } = await client.group.get(gid);
  const { response } = await client.group.update({ name: g.name, currency: g.currency, inventoryEnabled: on }, gid);
  expect(response.status).toBe(200);
}

describe("inventory", () => {
  test("the setting is off by default and survives updates from clients that don't send it", async () => {
    const { client } = await factories.client.singleUse();
    const { data: user } = await client.user.self();
    const gid = user.item.defaultGroupId;

    const { data: initial } = await client.group.get(gid);
    expect(initial.inventoryEnabled).toBe(false);

    const { data: enabled } = await client.group.update(
      { name: initial.name, currency: "eur", inventoryEnabled: true },
      gid
    );
    expect(enabled.inventoryEnabled).toBe(true);

    const { data: renamed } = await client.group.update({ name: initial.name, currency: "eur" }, gid);
    expect(renamed.inventoryEnabled).toBe(true);
  });

  test("checks are recorded with user and history, and drive the due filter", async () => {
    const { client } = await factories.client.singleUse();
    await setInventory(client, true);
    const { data: self } = await client.user.self();
    const { data: types } = await client.entityTypes.getAll();
    const itemType = types.find(t => !t.isLocation)!;

    const mk = async (name: string) =>
      (
        await client.items.create({
          name,
          description: "",
          quantity: 1,
          parentId: null,
          entityTypeId: itemType.id,
          tagIds: [],
        })
      ).data;
    const checked = await mk("Checked");
    const unchecked = await mk("Unchecked");

    const { response, data: out } = await client.items.inventory.record(checked.id, { status: "found" });
    expect(response.status).toBe(200);
    expect(out.inventoryStatus).toBe("found");
    expect(out.lastInventoriedBy?.id).toBe(self.item.id);
    expect(out.lastInventoriedAt).toBeTruthy();

    // Never inventoried: only the unchecked one.
    const { data: due } = await client.items.getAll({ inventoryDueBefore: "1970-01-01" });
    const dueIds = due.items.map(i => i.id);
    expect(dueIds).toContain(unchecked.id);
    expect(dueIds).not.toContain(checked.id);

    const { data: history } = await client.items.inventory.history(checked.id);
    expect(history).toHaveLength(1);
    expect(history[0]!.status).toBe("found");
    expect(history[0]!.user?.name).toBe(self.item.name);
  });

  test("retiring requires a reason and archives; sold fills the sale fields", async () => {
    const { client } = await factories.client.singleUse();
    await setInventory(client, true);
    const { data: types } = await client.entityTypes.getAll();
    const itemType = types.find(t => !t.isLocation)!;
    const { data: item } = await client.items.create({
      name: "Bike",
      description: "",
      quantity: 1,
      parentId: null,
      entityTypeId: itemType.id,
      tagIds: [],
    });

    const bad = await client.items.inventory.record(item.id, { status: "retired" });
    expect(bad.response.status).toBe(422);

    const { response, data: out } = await client.items.inventory.record(item.id, {
      status: "retired",
      reason: "sold",
      note: "classifieds",
      soldTo: "Anna",
      soldPrice: 80,
      soldDate: "2026-11-02",
    });
    expect(response.status).toBe(200);
    expect(out.archived).toBe(true);
    expect(out.soldTo).toBe("Anna");
    expect(out.soldPrice).toBe(80);
    expect(out.soldNotes).toBe("classifieds");
    expect(out.soldDate).toBe("2026-11-02");
  });

  test("another collection's item is not found", async () => {
    const { client: a } = await factories.client.singleUse();
    const { client: b } = await factories.client.singleUse();
    await setInventory(a, true);
    await setInventory(b, true);
    const { data: types } = await a.entityTypes.getAll();
    const { data: item } = await a.items.create({
      name: "Private",
      description: "",
      quantity: 1,
      parentId: null,
      entityTypeId: types.find(t => !t.isLocation)!.id,
      tagIds: [],
    });

    const res = await b.items.inventory.record(item.id, { status: "found" });
    expect(res.response.status).toBe(404);
  });

  test("turned off, the server refuses checks and the history but keeps them", async () => {
    const { client } = await factories.client.singleUse();
    await setInventory(client, true);
    const { data: types } = await client.entityTypes.getAll();
    const { data: item } = await client.items.create({
      name: "Lamp",
      description: "",
      quantity: 1,
      parentId: null,
      entityTypeId: types.find(t => !t.isLocation)!.id,
      tagIds: [],
    });
    expect((await client.items.inventory.record(item.id, { status: "found" })).response.status).toBe(200);

    await setInventory(client, false);
    expect((await client.items.inventory.record(item.id, { status: "missing" })).response.status).toBe(403);
    expect((await client.items.inventory.record(item.id, { status: "retired", reason: "lost" })).response.status).toBe(
      403
    );
    expect((await client.items.inventory.history(item.id)).response.status).toBe(403);
    const { data: kept } = await client.items.get(item.id);
    expect(kept.inventoryStatus).toBe("found");
    expect(kept.archived).toBe(false);

    await setInventory(client, true);
    const { data: history } = await client.items.inventory.history(item.id);
    expect(history).toHaveLength(1);
  });
});
