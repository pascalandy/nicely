---
name: dateutils
description: Add or subtract days, business days, weeks, months, years, hours, or minutes from a date or a time, shift a list of dates, compute due dates from a list of durations, move each date inside a text, and print the result in another format, language, calendar, or time zone.
---

# dateutils

dateadd 0.4.11 or newer is required. It is free and needs no account. It ships in the package `dateutils`.

## Choose a command

- Use `ncly dateutils add` for one date. The duration `0d` only converts it to another format or time zone
- Use `ncly dateutils add-list` for a file with one date per line
- Use `ncly dateutils add-durations` for several deadlines from one date, with one duration per line
- Use `ncly dateutils add-text` to move the dates inside a document. It prints the new text, and never changes the file

This provider only adds. For the time between two dates, use `ncly qalculate calculate`.

## Write a duration

- `y`, `mo`, `w`, and `d` change the date. `b` counts business days, Monday to Friday, without holidays
- `h`, `m`, and `s` change the time. `rs` counts seconds with the leap seconds. `m` is a minute, never a month
- The order counts. `1mo 1d` and `1d 1mo` can give two dates
- One month after January 31 is the last day of February
- Subtract with a negative duration after `--`, such as `ncly dateutils add 2026-03-01 --json -- -10b`. A sign holds for the parts that follow it

## Write a format

- Date: `%Y %y %m %b %B %d %a %A %F`. Time: `%H %I %M %S %p %T`. Other: `%s` for Unix seconds, `%Z` for the offset
- Only for a result, week and year: `%j` day of the year, `%V` ISO week, `%G` its year, `%u` weekday, and `%q` quarter, as `04`
- Only for a result, other forms: `%dth` ordinal, `%-d` without the zero, and `%Od %Om %OY` Roman numerals
- An input format describes the whole value. In `add-text`, it describes only the date

## Read the answer

- `number` is present only when the result is a plain number, such as `%s` or `jdn`
- `adjusted` is true when a date of the input does not exist, such as February 30. dateadd then used the last day of that month
- In `add-text`, compare `date_count` with the dates that you expect. `ignored_count` counts the values without the time or the date that a part of the duration needs
- Without a zone, a time is in UTC. A result shows no offset unless the format holds `%Z`, so `10:00:00+05:00` becomes `05:00:00`. In `add-text`, `+05` and `+0500` count as offsets too
- A result with a time has the form `2026-01-31T09:30:00` unless you give a format, also in `add-text`

## Know the limits

- `DATEUTILS_PART_MISSING` refuses hours on a date without a time, because dateadd would drop them
- With a time zone, only the years 1971 to 2036 are accepted, because dateadd is wrong outside them. `add-text` takes no time zone
- `--locale` and `--from-locale` exclude each other, because dateadd reads English names when it gets both
- A fraction of a second is refused. In `add-text`, it stays as it was
- In `add-text`, only dates such as `2026-01-31` move, alone or with a time. Give an input format for another form
- An input format finds each text that fits it. `%d/%m` also takes the start of `31/01/2026`, so give `%d/%m/%Y` too
- In `add-text`, `2012-03-01-04` and `2012-01-31T10:61:00` stay as they are, because they are no dates
