import { parseMonthInput, shiftMonth } from '../dates';

export default function MonthPicker({
  value,
  onChange,
  label = 'Month',
}: {
  value: string;
  onChange: (month: string) => void;
  label?: string;
}) {
  return (
    <div className="toolbar">
      {label ? <span>{label}</span> : null}
      <button type="button" className="secondary" onClick={() => onChange(shiftMonth(value, -1))}>
        Prev
      </button>
      <input
        type="month"
        min="2000-01"
        max="2100-12"
        value={value}
        onChange={(e) => {
          const next = parseMonthInput(e.target.value);
          if (next) onChange(next);
        }}
      />
      <button type="button" className="secondary" onClick={() => onChange(shiftMonth(value, 1))}>
        Next
      </button>
    </div>
  );
}
