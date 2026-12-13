import { FONT_OPTIONS } from "@/lib/appearance/constants";
import { setFont, useAppearance } from "@/lib/appearance/store";
import { optionClass } from "./option-class";
import { SettingsCard } from "./SettingsCard";

/** Typeface picker: each tile previews its own font. */
export function FontCard() {
  const appearance = useAppearance();
  return (
    <SettingsCard id="font" title="Font" description="The typeface used across the app.">
      <fieldset className="grid grid-cols-1 gap-2 sm:grid-cols-2">
        <legend className="sr-only">Font</legend>
        {FONT_OPTIONS.map((option) => {
          const selected = appearance.font === option.id;
          return (
            <label
              key={option.id}
              data-test={`desktop-font-${option.id}`}
              className={optionClass({ selected })}
              style={{ fontFamily: option.stack }}
            >
              <input
                type="radio"
                name="font"
                className="sr-only"
                checked={selected}
                onChange={() => setFont({ font: option.id })}
              />
              <strong className="text-lg">Aa {option.label}</strong>
              <small className="text-xs text-base-content/70">{option.hint}</small>
            </label>
          );
        })}
      </fieldset>
    </SettingsCard>
  );
}
