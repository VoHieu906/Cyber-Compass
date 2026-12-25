# Computer Networking 101: how this course is made

The design notes of the course `backend/content/courses/computer-networking-101.yaml` and the source of its images. Read this before you change a lesson or an image, so that the story, the addresses, the terms and the colours stay the same.

## The approach

- **For complete beginners.** Difficulty 1, English that is easy to read as a second language.
- **One story.** One short message goes from a program on a laptop to a program on a server, and an answer comes back. Every lesson starts from the question the lesson before left open, and ends by opening the next one.
- **Why before how.** Each idea arrives as the answer to a problem the message has just met.
- **Different from Networking Fundamentals**, which is a short reference, topic by topic. This course is one journey, and it goes inside the computer (chapter 6).
- **Shown twice.** Every concept has a visual and a second view (a worked example, a comparison, or another kind of drawing). Difficult topics go: intuition, worked example with real numbers, rule, practice.
- **Humour helps the memory, never replaces the explanation.** A joke is about the idea itself. No slang, no culture a second-language reader would miss. Warnings and definitions are plain.

## The cast

| Who | What they are | How they behave |
|---|---|---|
| **Nia** (she) | A person with a laptop | Hungry. Her program asks the question |
| **Otto** (he) | A baker with a server | His program knows how much cake is left |
| **Pim** (he) | A packet (from lesson 2) | Small, brave, in a hurry, lives for a few hundredths of a second. Reads only the label meant for the current step |
| **Bram** (he) | Nia's home router | Polite and very fast. Knows only the next step. At home he also keeps one small notebook (NAT, lesson 11) |
| **Kit** (they) | A kernel (from lesson 20; every computer has one; Nia's and Otto's look alike) | The strict caretaker of the building: holds every key, and carries every parcel between the door and the flats |
| **Lena** (she) | Nia's sister | Sends and streams films. Stands for everybody else on the network |
| **Mallory** (she) | A guest who is not there for the cake | The attacker, always. Lessons 6, 26, 28 and wherever someone lies |

A character arrives when the story needs them, never in a list.

**Two pictures, everywhere:** a block of flats for "the right machine, then the right program" (Kit is its caretaker), and the road for everything between machines. No third big picture for the same idea.

The message is `Is there cake?` (14 bytes). The answer is `Yes. One slice.` (15 bytes).

Each chapter also has its own small event, so one question does not have to carry 35 lessons:

| Chapter | What happens |
|---|---|
| 1 | Nia asks, Otto's program answers |
| 2 | A full house: Nia's sister streams a film, a printer prints, everyone shares the home network |
| 3 | Nia gives a party, and twenty guests bring phones |
| 4 | The question crosses the city, and the direct cable between two providers breaks |
| 5 | Otto sends his whole cake recipe, and not one byte may be missing |
| 6 | Inside the two computers, one parcel at a time |
| 7 | Somebody pretends to be Otto |
| 8 | The city festival: ten thousand people ask at once |
| 9 | One afternoon no answer comes, and Nia finds out why |

## The one map

Every image and topology shows the same road: Nia's laptop and Bram (home), provider A, provider B (a second router below them is the spare way between A and B), Otto's router, Otto's server.

## Length and time

**Target for a lesson:** 20 to 30 honest minutes, about 3,000 to 4,000 words with the text inside the blocks, at least 15 visuals, never more than two text sections in a row, at least one large image. A hard topic may be longer. More than 60 sections is two lessons.

**Honest minutes** are calculated, never estimated: every word a reader sees (counted as in Go's `documents.ReadingMinutes`) at 200 words a minute, plus half a minute to study each visual, table and piece of code, plus half a minute for each question. Rounded up.

A *visual* is an image or a drawn block. Text, callouts, steps, code and comparison tables are not.

`node scripts/course-media/computer-networking-101/measure.mjs` prints all of this for every lesson and fails when a lesson states other minutes; `--set` writes the right ones.

**Every added fact has a source that somebody opened**, cited on its section. After a lesson is written, somebody else opens the sources and checks every claim. What cannot be confirmed is left out.

## How a lesson is written

"Subnetting, step by step" and "TCP: a reliable conversation" are the models. They may stay at 40 to 45 minutes; every other lesson keeps the target above. A topic that truly needs more becomes two lessons, or the report says why not.

1. **List what the neighbours already explain** (at least the two lessons before and the two after), and refer to them instead of teaching it again.
2. **Vary the shape.** Not every lesson needs a timeline, a list of wrong beliefs and an attacker scene. Choose what fits the topic.
3. **One idea, one strongest form.** A picture, a table and a text that say the same are two too many. Each section teaches something new or shows it in a truly different way.
4. **Open the source first, then write.** A computer's output is copied from a computer that ran the command; a command nobody could try says so in the text. Statements about Windows and macOS come from the makers' own pages.
5. **Numbers made up for an exercise are introduced as an example.** Nia, Otto and the others are clearly a story; real events are clearly real and have a source.
6. **Check on two widths,** 1408 and 390 pixels. Labels in a sequence stay under about 30 characters, or a phone cuts them off.
7. **A separate reviewer** opens the sources and checks every added claim. A second one reads as a beginner.

Limits of the blocks worth knowing: 3 questions in one knowledge check (use "Check yourself: halfway" for more), 5 actors in a sequence, 4 columns in a table, 24 items in a cluster, 7 stops in a tension.

## The addresses (the same in every lesson)

| Thing | Value |
|---|---|
| Nia's laptop | `192.168.1.23/24`, MAC `00:00:5e:00:53:23` |
| Nia's home router (Bram), inside | `192.168.1.1`, MAC `00:00:5e:00:53:01` |
| Nia's home router, outside | `203.0.113.7` |
| Otto's server | `198.51.100.20/24`, MAC `00:00:5e:00:53:20` |
| Router of Otto's network | `198.51.100.1` |
| Name of the server | `cake.example.com` |
| Otto's first program | TCP port `7000`; later the website on `443` |
| Nia's port | `51000` |
| Name server Nia uses | `192.0.2.53` |
| The café: Nia's laptop, Tom's phone | `10.8.0.51`, `10.8.0.77` |
| The CDN of the festival (one address, three cities; lesson 32) | `192.0.2.80` |
| The shop after its move to the cloud (lessons 34 and 35) | `192.0.2.120` |

Sizes used everywhere: 14 bytes of message, 20 of TCP header, 20 of IPv4 header, 14 of Ethernet header and 4 of frame check: a 54-byte packet in a 72-byte frame.

## The lessons

| # | Chapter and lesson | Opens with | Leaves open |
|---|---|---|---|
| | **1. The big picture** | | |
| 1 | Two programs and a question | What is a network for? | How do millions share the same cables? |
| 2 | Why messages travel in packets | How to share a line | How does a packet know what to do at each step? |
| 3 | Layers: read only your own label | Who reads what | How do bits cross one real cable? |
| | **2. The local network** | | |
| 4 | From bits to frames | Crossing one link | What if there are twenty machines, not two? |
| 5 | Switches and VLANs | Who gets the frame | How does the laptop learn the router's MAC address? |
| 6 | ARP: who has this address? | IP to MAC | What if there is no cable? |
| 7 | Wi-Fi: sharing the air | One room, one air | How do you name a machine that is far away? |
| | **3. Addresses** | | |
| 8 | IPv4 addresses | An address that says where | How do you split a network? |
| 9 | Subnetting, step by step | Near or far? | Who gives out the addresses? |
| 10 | DHCP: getting an address | A new laptop | Why does half the world use 192.168.1.1? |
| 11 | Private addresses and NAT | Sharing one address | Are there no more addresses? |
| 12 | IPv6: a bigger map | Enough for everything | Who carries Pim across the internet? |
| | **4. Across the internet** | | |
| 13 | Routers and the next hop | Bram's table | Who wrote the table? |
| 14 | How routers learn the way | Maps and rumours, and BGP | What happens when a packet cannot go on? |
| 15 | ICMP: news from the road | Errors, ping, traceroute | Arrived at the machine: which program? |
| | **5. Reliable delivery** | | |
| 16 | Ports and UDP | Which program? | What if the packet is lost? |
| 17 | TCP: a reliable conversation | Loss, order, repeats | Why is it slow over a long distance? |
| 18 | Latency, bandwidth and flow control | How much to have on the road | What if the road is full? |
| 19 | Congestion control | Sharing the road | What happens inside the machine? |
| | **6. Inside the computer** | | |
| 20 | Sockets: a program's door to the network | What a program holds | How does a server wait for strangers? |
| 21 | Servers, clients and listening | bind, listen, accept, connect | How do bytes get from the card to the socket? |
| 22 | A packet arrives | Wire to program | And the way out? |
| 23 | A packet leaves | Program to wire | What if a million arrive at once? |
| 24 | When traffic is heavy | Batches, full buffers, floods | Where can the system say no? |
| 25 | Where the system can step in | Firewall, loopback, virtual networks | Nobody types 198.51.100.20 |
| | **7. Names and applications** | | |
| 26 | DNS: from names to addresses | The name | What do we say once connected? |
| 27 | HTTP: asking for things | The web's language | Who else can read this? |
| 28 | TLS: a private conversation | Secrecy and proof | Three round trips before the first byte? |
| 29 | QUIC and HTTP/3 | Saving round trips | What about messages for someone who is not online? |
| 30 | Email: store and forward | The oldest friend | Who should be let in? |
| | **8. Modern networks** | | |
| 31 | Firewalls and VPNs | Doors and tunnels | One server, a million visitors |
| 32 | Load balancers and CDNs | Many servers, near you | Who owns all these machines? |
| 33 | Networks in the cloud | A network you draw | When it breaks, where do you look? |
| | **9. Putting it together** | | |
| 34 | Troubleshooting: a method | Halving the problem | Can you tell the whole story? |
| 35 | The whole journey | Everything at once | |

## The three labs

| After | Lab | Level | The question behind it |
|---|---|---|---|
| Chapter 3 | Some desks see each other, some do not | 1 | A rogue DHCP server and a wrong mask |
| Lesson 31 | Small pages load, large ones hang | 2 | Path MTU across a VPN |
| Chapter 8 | It fails only sometimes | 3 | Network or computer? Asymmetric routing and a full queue |

## Terms

One word for one thing, defined in bold at first use.

| Use | Not | First defined in |
|---|---|---|
| program (process only when quoting a tool) | application, app, process | 1 |
| host: any computer that sends or receives for itself | node, station, endpoint | 1 |
| link | line, wire, medium | 1 |
| packet: the unit IP carries | datagram (except once, UDP) | 2 |
| header | label only as the picture for it | 3 |
| frame: the unit one link carries | packet for a frame | 4 |
| network card | NIC, adapter, interface (interface in Linux output, explained there) | 4 |
| router; default gateway explained once | gateway | 1, 9 |
| prefix, prefix length | netmask only next to the prefix length | 8 |
| segment: the unit TCP carries | packet for a segment | 17 |
| kernel: the core of the operating system | OS, system for the kernel | 20 |
| buffer: memory where bytes wait | queue only for an ordered line of packets | 18 |
| drop: throw a packet away without telling | lose for a deliberate drop | 2 |

## Colours

The same in the images and the blocks, so a colour is recognised across the course. The words always say it too.

| Meaning | Block slot | In images |
|---|---|---|
| The message, the program | `k1` blue | `#2563EB` |
| Ethernet, Wi-Fi, one link | `k2` amber | `#B45309` |
| TCP, UDP, ports | `k3` violet | `#7C3AED` |
| IP, routing | `k4` teal | `#0F766E` |
| Trouble: loss, attack | `k5` magenta | `#BE185D` |
| The kernel and the inside of the computer | `k6` olive | `#4D7C0F` |

## Images

- Drawn by `draw.mjs` in this folder (SVG, turned into WebP by `sharp`, which the frontend already has). Run it from the repository root: `node scripts/course-media/computer-networking-101/draw.mjs [name …]`. It writes into `backend/content/courses/media/computer-networking-101/`.
- Pure white background, drawn on a canvas 1000 units wide (saved at 2000 pixels). No text below 30 units, about 11 pixels on a 390-pixel phone.
- Short labels, one idea per image, no logos, nothing copied.
- An image is used only where a block cannot show the idea as well. Look at every image after drawing it.
- The import never changes the alt text of a stored image: write it carefully the first time.
