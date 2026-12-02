import { render, screen } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import {
  Combobox,
  ComboboxChip,
  ComboboxChips,
  ComboboxChipsInput,
  ComboboxInput,
  ComboboxValue,
} from "./combobox"

describe("Combobox", () => {
  it("names the clear button", () => {
    render(
      <Combobox<string> items={["checkout"]} defaultValue="checkout">
        <ComboboxInput
          aria-label="Service"
          showClear
          clearLabel="Clear service"
        />
      </Combobox>
    )
    expect(screen.getByRole("button", { name: "Clear service" })).toBeTruthy()
  })

  it("names each chip's remove button after its value", () => {
    render(
      <Combobox
        multiple
        items={["us-east", "eu-west"]}
        defaultValue={["us-east", "eu-west"]}
      >
        <ComboboxChips>
          <ComboboxValue>
            {(selected: string[]) => (
              <>
                {selected.map((value) => (
                  <ComboboxChip key={value} removeLabel={`Remove ${value}`}>
                    {value}
                  </ComboboxChip>
                ))}
                <ComboboxChipsInput aria-label="Region" />
              </>
            )}
          </ComboboxValue>
        </ComboboxChips>
      </Combobox>
    )
    expect(screen.getByRole("button", { name: "Remove us-east" })).toBeTruthy()
    expect(screen.getByRole("button", { name: "Remove eu-west" })).toBeTruthy()
  })
})
