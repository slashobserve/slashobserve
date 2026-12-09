import { createCn } from "cn/config"

export const cn = createCn({
  extend: {
    theme: { radius: ["chip", "control", "segment", "tile", "item", "card"] },
  },
})
