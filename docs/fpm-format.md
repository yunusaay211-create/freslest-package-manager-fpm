# FPM1 wire format and SDK

FPM1 is the standalone application format for Freslest OS with VM1. It is a single bounded byte array. It contains no filenames, ZIP entries, executable native functions or firmware. Little endian, 245–4096 bytes. The target is ESP32-S3 N16R8, API 1 / runtime 1, ABI 2. [Project JSON](vm.schema.json) stays on the computer. The on-device manifest uses the following fixed fields. The format pins the entry at instruction zero and supports all three release profiles.

| Offset | Size | Value |
| --- | --- | --- |
| 0 | 4 | ASCII FPM1 |
| 4 | 3 | ABI 2, chip 9, VM 1 |
| 7 | 1 | 1 for graphics, 3 for graphics and key input |
| 8 | 1 | 0 C, 1 C++, 2 C#, 3 Python |
| 9 | 1 | Category 1–4 |
| 10 | 2 | Instruction count N from 1 to 512 |
| 12 | 4 | Application version 1–999999 |
| 16 | 25 | Lowercase alphanumeric ID with optional interior or trailing hyphens |
| 41 | 35 | Name |
| 76 | 30 | Developer |
| 106 | 97 | Description |
| 203 | 5 | Minimum OS components 1,5,4 and two zero bytes |
| 208 | 5 × N | Opcode byte and 32-bit operand |
| 208 + 5 × N | variable | Zero-terminated literal bytes in instruction order |
| end − 32 | 32 | SHA-256 of every preceding byte |

All metadata strings are printable ASCII with a terminator and zero padding. Text literals are UTF-8 up to 45 bytes on one line. The panel font supports basic Latin and Turkish additions. Use portable IDs. Package validity and authorship differ. The web worker signs an ABI 1 envelope with the existing P-256 key. It binds the application ID, name, version, asset size and full FPM SHA-256. The OS checks this signature and the asset before running. The first line is reserved for “FPM1 / Freslest VM”. Other ABI 1 clients can show the compatibility message. The full asset is required for execution. Existing store key rotation and authorization rules still apply.

## VM

0 halt, 1 push signed literal, 2 load, 3 store, 4–8 add/subtract/multiply/divide/remainder, 9–14 equal/not equal/less/less or equal/greater/greater or equal, 15 jump, 16 jump if zero, 17 print literal, 18 print number, 19 clear, 20 wait for key, 21 delay, 22 rectangle, 23 milliseconds. Unsupported opcodes, nonzero unused operands, invalid flag combinations, incorrect stack depths and jumps into expressions fail verification. Jumps use absolute instruction indices. Text operands use offsets into the literal area. Require an empty stack at jump boundaries and final halt.

32 variables, 16 operand words, 1024 instructions per resume, 8 rows of text, 8 RGB565 rectangles. Integers use 32-bit two’s-complement wrap and signed comparisons. Division truncates toward zero. Division by zero or INT_MIN divided by −1 faults. Positions use a 280 by 96 client area. The host trace uses logical milliseconds and stops after 65536 operations. Board time is the low 32 bits of the millisecond clock. The device keeps fixed-size state in PSRAM. Input, time and display are the only runtime services. No dynamic allocation or OS pointers are exposed to applications.

## Source profiles

| Function | C | C++ | C# | Python |
| --- | --- | --- | --- | --- |
| Show text | freslest_print | Freslest::print | UI.Print | freslest.print |
| Show integer | freslest_number | Freslest::number | UI.Number | freslest.number |
| Clear | freslest_clear | Freslest::clear | UI.Clear | freslest.clear |
| Rectangle | freslest_rect | Freslest::rect | UI.Rect | freslest.rect |
| Input | freslest_key | Freslest::key | UI.Key | freslest.key |
| Timer | freslest_ticks | Freslest::ticks | UI.Ticks | freslest.ticks |
| Yield | freslest_delay | Freslest::delay | UI.Delay | freslest.delay |

A literal or expression is printed on its own line. Clear resets rows and rectangles. Rect takes x, y, width, height, RGB565. Key waits for an edge. Values 1 through 6 are OK, Up, Down, Left, Right and Fire. Back belongs to the shell. Delay accepts 16–60000 ms and returns to the event loop until its deadline. The examples in templates are the exact entry syntax. Use decimal integers, arithmetic, comparisons, assignments, if/else and while. Use braces for C-family blocks and spaces for Python indentation. Python excludes floating division. Only main is callable. Names use a single app scope. Variables are initialized by assignment. Use simple double-quoted literals. No recursion, pointers, arrays, dynamic imports, host scripts or extra source units. C and C++ accept installed constant headers such as colors.h with decimal #define values. The legacy native card SDK uses its own ABI.

The CLI implements those grammars directly. C# does not produce IL. Python does not produce .mpy. No general C++, C#, Python or C implementation is bundled. This selection keeps runtime costs independent of source language. Support remains experimental pending device validation.
