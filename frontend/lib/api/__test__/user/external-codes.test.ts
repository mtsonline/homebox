import { describe, expect, test } from "vitest";
import { factories } from "../factories";
import type { UserClient } from "../../user";

async function turnOn(client: UserClient, uniqueDefault = false) {
  const { data: user } = await client.user.self();
  const gid = user.item.defaultGroupId;
  const { data: g } = await client.group.get(gid);
  const { response } = await client.group.update(
    { name: g.name, currency: g.currency, externalCodesEnabled: true, externalCodesUniqueDefault: uniqueDefault },
    gid
  );
  expect(response.status).toBe(200);
}

describe("external codes", () => {
  test("one code finds the item and the location that carry it", async () => {
    const { client } = await factories.client.singleUse();
    await turnOn(client);
    const { data: types } = await client.entityTypes.getAll();
    const code = "https://example.com/tag/7?src=qr#x";

    for (const type of types) {
      const { response, data } = await client.items.create({
        name: type.name,
        description: "",
        quantity: 1,
        parentId: null,
        entityTypeId: type.id,
        tagIds: [],
        externalCode: `${code}\n`,
      });
      expect(response.status).toBe(201);
      expect(data.externalCode).toBe(code);
    }

    const { data: found } = await client.items.getByExternalCode(code);
    expect(found.map(e => e.name).sort()).toEqual(types.map(t => t.name).sort());
    expect((await client.items.getByExternalCode("unknown")).data).toEqual([]);
  });

  test("the setting is off by default and kept by clients that don't send it", async () => {
    const { client } = await factories.client.singleUse();
    const { data: user } = await client.user.self();
    const gid = user.item.defaultGroupId;

    const { data: group } = await client.group.get(gid);
    expect(group.externalCodesEnabled).toBe(false);

    const { data: on } = await client.group.update({ name: "On", currency: "eur", externalCodesEnabled: true }, gid);
    expect(on.externalCodesEnabled).toBe(true);

    expect(on.externalCodesUniqueDefault).toBe(false);
    const { data: unique } = await client.group.update(
      { name: "On", currency: "eur", externalCodesUniqueDefault: true },
      gid
    );
    expect(unique.externalCodesUniqueDefault).toBe(true);

    const { data: renamed } = await client.group.update({ name: "Renamed", currency: "eur" }, gid);
    expect(renamed.externalCodesEnabled).toBe(true);
    expect(renamed.externalCodesUniqueDefault).toBe(true);
  });

  test("a unique code is refused on another entity with the reason", async () => {
    const { client } = await factories.client.singleUse();
    await turnOn(client, true);
    const { data: types } = await client.entityTypes.getAll();
    const itemType = types.find(t => !t.isLocation)!;
    const make = (name: string, externalCode: string, externalCodeUnique?: boolean) =>
      client.items.create({
        name,
        description: "",
        quantity: 1,
        parentId: null,
        entityTypeId: itemType.id,
        tagIds: [],
        externalCode,
        externalCodeUnique,
      });

    const first = await make("Drill", "TAG-1");
    expect(first.data.externalCodeUnique).toBe(true);
    const second = await make("Saw", "TAG-1");
    expect(second.response.status).toBe(422);
    expect((second.data as unknown as { fields: Record<string, string> }).fields.externalCode).toContain("Drill");

    // Shared on purpose: allowed for several.
    expect((await make("Peas 1", "4006381333931", false)).response.status).toBe(201);
    expect((await make("Peas 2", "4006381333931", false)).response.status).toBe(201);

    // Only the setting changes: the patch keeps the code's unique flag.
    const saw = await make("Saw", "TAG-2");
    const { response } = await client.items.patch(saw.data.id, { id: saw.data.id, externalCode: "TAG-3" });
    expect(response.ok).toBe(true);
    const { data: got } = await client.items.get(saw.data.id);
    expect(got.externalCode).toBe("TAG-3");
    expect(got.externalCodeUnique).toBe(true);

    // Turned off: the lookup finds nothing, the codes stay.
    const { data: user } = await client.user.self();
    const gid = user.item.defaultGroupId;
    const { data: g } = await client.group.get(gid);
    await client.group.update({ name: g.name, currency: g.currency, externalCodesEnabled: false }, gid);
    expect((await client.items.getByExternalCode("TAG-1")).data).toEqual([]);
    expect((await client.items.get(first.data.id)).data.externalCode).toBe("TAG-1");
  });
});
