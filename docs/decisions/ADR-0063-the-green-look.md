# ADR-0063: The green look and the overview

**Status:** accepted. The owner sent a picture of a dashboard and wrote "This is the theme". It replaces the colours,
the letters and the plate of [ADR-0041](ADR-0041-look-and-ways-around.md). Its rules for parts, styles and motion stay.

- **Green on white cards, over a wall with a breath of mint.** Buttons are green, links blue. The green is darker than
  in the picture, because white words on that one are too hard to read.
- **Colours of the place:** a society is green, a management company blue, our own staff violet. The name plate and
  `data-kind` keep their job. The plate lost its frame and screws and got a house.
- **Letters:** Figtree, which has the rupee sign. Hindi, Marathi and Kannada keep Anek.
- **A bar at the top of a wide screen** holds the search, the bell and the account. On a phone nothing moved.
- **Round icons in four tints** tell parts apart. Words always say the same.
- **The home screen of the office begins with an overview:** what homes owe, repairs, staff, decisions, the budget, the
  meetings and the latest messages. It adds nothing to the API. Each figure is counted from the screen it leads to, and
  shows only to those who may open that screen. An owner has `finance.invoice.view` for their own bills, so what all
  homes owe asks `seesDues`, as the menu does.
- **Work is a board** with a column for each stage. Cards are not dragged: giving work to someone and finishing it ask
  for a name or a note.
- **The colours of the charts** were checked for people who see colours differently. The number stands beside each.

## Not taken from the picture

The advert for a dearer plan, the photos of people (we keep none) and "20% more than last month": we keep no figures of
earlier days to compare with, and do not make them up.
