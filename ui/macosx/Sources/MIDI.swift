/*
 * MIDI.swift
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

import CoreMIDI
import Foundation

/// MIDI keyboards, for the editor.
///
/// The editor reads a keyboard through Web MIDI, and WebKit has none: Safari
/// never shipped it, and a web view is Safari. So in here the keyboards are
/// read the Mac's own way, through CoreMIDI, and what is played is handed to
/// the page — which writes it exactly as it writes a key from Web MIDI.
///
/// Three things pass between the two. The page asks for the list of
/// keyboards, and is sent it, and is sent it again whenever one is plugged
/// in or taken out. The page says which one to listen to, or none. And every
/// key pressed on that one is sent to the page as a note and a velocity.
final class MIDIIn {
    private var client = MIDIClientRef()
    private var port = MIDIPortRef()
    /// The keyboard being listened to, by CoreMIDI's unique id, which stays
    /// the same when it is unplugged and plugged back in.
    private var listening: MIDIUniqueID?
    /// Running status: a keyboard may send the status byte once and then
    /// only notes and velocities, for as long as the status does not change.
    private var status: UInt8 = 0

    /// What to do with a key pressed or let go — let go is a velocity of
    /// nothing — and with a change to the list of keyboards. Both are
    /// called on the main thread.
    var onNote: ((Int, Int) -> Void)?
    var onChange: (() -> Void)?

    init() {
        MIDIClientCreateWithBlock("Gscore" as CFString, &client) { [weak self] _ in
            DispatchQueue.main.async {
                self?.reconnect()
                self?.onChange?()
            }
        }
        MIDIInputPortCreateWithBlock(client, "Gscore input" as CFString, &port) {
            [weak self] list, _ in
            self?.read(list)
        }
    }

    /// The keyboards there are, as the page lists them.
    func sources() -> [[String: String]] {
        var out: [[String: String]] = []
        for i in 0..<MIDIGetNumberOfSources() {
            let source = MIDIGetSource(i)
            guard source != 0 else { continue }
            out.append([
                "id": String(Self.uniqueID(of: source)),
                "name": Self.string(source, kMIDIPropertyDisplayName)
                    ?? Self.string(source, kMIDIPropertyName) ?? "MIDI keyboard",
                "manufacturer": Self.string(source, kMIDIPropertyManufacturer) ?? "",
            ])
        }
        return out
    }

    /// Listens to one keyboard, by its id, and to no other; nil or an id
    /// that is not there listens to none.
    func listen(to id: String?) {
        listening = id.flatMap { MIDIUniqueID($0) }
        reconnect()
    }

    /// Connects the port to the keyboard listened to and to nothing else:
    /// again whenever the list changes, so one plugged back in is heard.
    private func reconnect() {
        for i in 0..<MIDIGetNumberOfSources() {
            MIDIPortDisconnectSource(port, MIDIGetSource(i))
        }
        status = 0
        guard let want = listening else { return }
        for i in 0..<MIDIGetNumberOfSources() {
            let source = MIDIGetSource(i)
            if Self.uniqueID(of: source) == want {
                MIDIPortConnectSource(port, source, nil)
            }
        }
    }

    /// Picks the key presses out of what arrived. Off the main thread, as
    /// CoreMIDI calls it; the notes are handed over on it.
    private func read(_ list: UnsafePointer<MIDIPacketList>) {
        var pressed: [(Int, Int)] = []
        for packet in list.unsafeSequence() {
            let bytes = Self.bytes(of: packet)
            var i = 0
            while i < bytes.count {
                var b = bytes[i]
                if b >= 0xF8 { i += 1; continue }       // clock, active sensing
                if b & 0x80 != 0 {
                    // A status byte. System messages end running status and
                    // are not notes.
                    if b >= 0xF0 { status = 0; i += 1; continue }
                    status = b
                    i += 1
                    guard i < bytes.count else { break }
                    b = bytes[i]
                }
                let kind = status & 0xF0
                // How many data bytes this kind of message carries.
                let size = (kind == 0xC0 || kind == 0xD0) ? 1 : 2
                guard status != 0, i + size <= bytes.count else { break }
                // A key pressed, with how hard; and a key let go, as a
                // velocity of nothing — which is how many keyboards send a
                // note-off anyway. Playing in time needs both: how long a
                // note was held is half of what its length is.
                if kind == 0x90, size == 2 {
                    pressed.append((Int(bytes[i]), Int(bytes[i + 1])))
                } else if kind == 0x80, size == 2 {
                    pressed.append((Int(bytes[i]), 0))
                }
                i += size
            }
        }
        guard !pressed.isEmpty else { return }
        DispatchQueue.main.async { [weak self] in
            for (note, velocity) in pressed { self?.onNote?(note, velocity) }
        }
    }

    /// The bytes of one packet, read where they are: a packet can be longer
    /// than the 256 bytes its struct declares, the rest following on.
    private static func bytes(of packet: UnsafePointer<MIDIPacket>) -> [UInt8] {
        let count = Int(packet.pointee.length)
        guard count > 0, let offset = MemoryLayout<MIDIPacket>.offset(of: \.data) else {
            return []
        }
        let start = UnsafeRawPointer(packet).advanced(by: offset)
        return Array(UnsafeRawBufferPointer(start: start, count: count))
    }

    private static func uniqueID(of object: MIDIObjectRef) -> MIDIUniqueID {
        var id: MIDIUniqueID = 0
        MIDIObjectGetIntegerProperty(object, kMIDIPropertyUniqueID, &id)
        return id
    }

    private static func string(_ object: MIDIObjectRef, _ key: CFString) -> String? {
        var value: Unmanaged<CFString>?
        guard MIDIObjectGetStringProperty(object, key, &value) == noErr,
              let text = value?.takeRetainedValue() as String?, !text.isEmpty else {
            return nil
        }
        return text
    }
}
