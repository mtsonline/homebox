import { describe, expect, test } from "vitest";
import { factories } from "../factories";

describe("external codes", () => {
  test("one code finds the item and the location that carry it", async () => {
    const { client } = await factories.client.singleUse();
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

    const { data: renamed } = await client.group.update({ name: "Renamed", currency: "eur" }, gid);
    expect(renamed.externalCodesEnabled).toBe(true);
  });
});
